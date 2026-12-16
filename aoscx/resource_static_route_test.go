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

const routePath = "/rest/v10.09/system/vrfs/default/static_routes"

func staticRouteSwitch(t *testing.T, routeExists bool, requests *[]string) string {
	t.Helper()
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("/rest/v10.09/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "abc"})
	})
	mux.HandleFunc("/rest/v10.09/logout", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc(routePath, func(w http.ResponseWriter, r *http.Request) {
		if routeExists {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
	})
	mux.HandleFunc(routePath+"/", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		*requests = append(*requests, r.Method+" "+r.URL.EscapedPath()+" "+string(raw))
		mu.Unlock()
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/0"):
			w.Write([]byte(`{"id": 0, "type": "forward", "distance": 5, "ip_address": "10.2.0.1", "port": {"1/1/2": "x"}}`))
		case r.Method == http.MethodGet:
			w.Write([]byte(`{"prefix": "10.1.0.0/24"}`))
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusCreated)
		}
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "https://")
}

func TestResourceStaticRouteCreateReadsBack(t *testing.T) {
	var requests []string
	host := staticRouteSwitch(t, false, &requests)

	res := Provider().ResourcesMap["aoscx_static_route"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"prefix": "10.1.0.0/24", "next_hop_ip_address": "10.2.0.1"})
	if diags := res.CreateContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}
	if d.Id() != "default/10.1.0.0/24" || d.Get("distance") != 5 || d.Get("next_hop_interface") != "1/1/2" {
		t.Fatalf("unexpected state: %v", d.State())
	}
}

// Create on an existing route must replace its next hop with the configured one.
func TestResourceStaticRouteCreateOnExistingRouteReplacesNexthop(t *testing.T) {
	var requests []string
	host := staticRouteSwitch(t, true, &requests)

	res := Provider().ResourcesMap["aoscx_static_route"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"prefix": "10.1.0.0/24", "type": "reject"})
	if diags := res.CreateContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}

	var posted map[string]interface{}
	for _, request := range requests {
		if strings.HasPrefix(request, "POST ") {
			json.Unmarshal([]byte(request[strings.Index(request, "{"):]), &posted)
		}
	}
	if posted["type"] != "reject" {
		t.Fatalf("the configured next hop must be created, got %v", requests)
	}
}

func TestResourceStaticRouteImport(t *testing.T) {
	d, err := importWith(t, resourceStaticRoute(), "red/10.1.0.0/24")
	if err != nil || d.Get("vrf") != "red" || d.Get("prefix") != "10.1.0.0/24" {
		t.Fatalf("unexpected import: %v %v", d.State(), err)
	}
	for _, id := range []string{"10.1.0.0", "", "red/"} {
		if _, err := importWith(t, resourceStaticRoute(), id); err == nil {
			t.Errorf("%q must be rejected", id)
		}
	}
}

func TestDataSourceStaticRouteRead(t *testing.T) {
	var requests []string
	host := staticRouteSwitch(t, false, &requests)

	d, failed := readDataSource(t, "aoscx_static_route", map[string]interface{}{"prefix": "10.1.0.0/24"}, host)
	if failed || d.Get("distance") != 5 || d.Get("next_hop_ip_address") != "10.2.0.1" {
		t.Fatalf("unexpected data source: %v", d.State())
	}
}
