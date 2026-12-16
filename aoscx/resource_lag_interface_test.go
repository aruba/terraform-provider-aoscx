package aoscx

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

const lagJSON = `{"name": "lag1", "type": "lag", "admin": "up", "description": "uplink", "lacp": "active", "interfaces": {"1/1/2": "x", "1/1/1": "y"}, "other_config": {"mclag_enabled": false, "lacp-time": "fast"}}`

func lagSwitch(t *testing.T, postStatus int, requests *[]string) string {
	t.Helper()
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("/rest/v10.09/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "abc"})
	})
	mux.HandleFunc("/rest/v10.09/logout", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/rest/v10.09/system/interfaces", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(postStatus)
	})
	mux.HandleFunc("/rest/v10.09/system/interfaces/lag1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Write([]byte(lagJSON))
			return
		}
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		*requests = append(*requests, r.Method+" "+string(raw))
		mu.Unlock()
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "https://")
}

func TestResourceLagInterfaceCreateReadsBack(t *testing.T) {
	var requests []string
	host := lagSwitch(t, http.StatusCreated, &requests)

	res := Provider().ResourcesMap["aoscx_lag_interface"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"name": "lag1", "lacp_rate": "fast"})
	if diags := res.CreateContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}
	if d.Id() != "lag1" || d.Get("lacp_mode") != "active" || d.Get("interfaces").(*schema.Set).Len() != 2 {
		t.Fatalf("unexpected state: %v", d.State())
	}
}

// Create on an existing LAG must apply the configured values.
func TestResourceLagInterfaceCreateOnExistingLagAppliesConfiguration(t *testing.T) {
	var requests []string
	host := lagSwitch(t, http.StatusBadRequest, &requests)

	res := Provider().ResourcesMap["aoscx_lag_interface"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"name": "lag1", "description": "new"})
	if diags := res.CreateContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}

	if len(requests) != 1 || !strings.HasPrefix(requests[0], "PUT ") {
		t.Fatalf("expected one PUT, got %v", requests)
	}
	var body map[string]interface{}
	json.Unmarshal([]byte(strings.TrimPrefix(requests[0], "PUT ")), &body)
	if body["description"] != "new" || len(body["interfaces"].([]interface{})) != 2 {
		t.Fatalf("configured description must be applied and members kept, got %v", body)
	}
}

func TestDataSourceLagInterfaceRead(t *testing.T) {
	var requests []string
	host := lagSwitch(t, http.StatusCreated, &requests)

	d, failed := readDataSource(t, "aoscx_lag_interface", map[string]interface{}{"name": "lag1"}, host)
	if failed || d.Get("lacp_rate") != "fast" || d.Get("description") != "uplink" {
		t.Fatalf("unexpected data source: %v", d.State())
	}
}
