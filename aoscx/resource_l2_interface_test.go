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

// A physical port always exists: Create must send the configured admin state
// and not the one read from the switch.
func TestResourceL2InterfaceCreateOnExistingPortAppliesAdminState(t *testing.T) {
	var mu sync.Mutex
	sent := ""

	mux := http.NewServeMux()
	mux.HandleFunc("/rest/v10.09/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "abc"})
	})
	mux.HandleFunc("/rest/v10.09/logout", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/rest/v10.09/system/vlans/10", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"id": 10, "name": "V10"}`))
	})
	mux.HandleFunc("/rest/v10.09/system/interfaces", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	})
	mux.HandleFunc("/rest/v10.09/system/interfaces/1%2F1%2F1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Write([]byte(`{"name": "1/1/1", "admin": "down"}`))
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]interface{}
		json.Unmarshal(raw, &body)
		if admin, ok := body["admin"].(string); ok {
			mu.Lock()
			sent = admin
			mu.Unlock()
		}
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()

	res := Provider().ResourcesMap["aoscx_l2_interface"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{
		"interface": "1/1/1", "admin_state": "up", "vlan_mode": "access", "vlan_tag": 10,
	})
	session := newSwitchSession(strings.TrimPrefix(srv.URL, "https://"), "admin", "pwd")

	if diags := res.CreateContext(context.Background(), d, session); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}

	mu.Lock()
	defer mu.Unlock()
	if sent != "up" {
		t.Fatalf("configured admin state must be sent, got %q", sent)
	}
}
