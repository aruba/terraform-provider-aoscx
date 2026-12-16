package aoscx

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// ospfSwitch simulates a switch where the OSPF objects already exist.
func ospfSwitch(t *testing.T, requests *[]string) string {
	t.Helper()
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("/rest/v10.09/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "abc"})
	})
	mux.HandleFunc("/rest/v10.09/logout", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/rest/v10.09/", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		*requests = append(*requests, r.Method+" "+r.URL.EscapedPath()+" "+string(raw))
		mu.Unlock()
		switch {
		case r.Method == http.MethodPost:
			w.WriteHeader(http.StatusBadRequest)
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/system/interfaces/"):
			w.Write([]byte(`{"ospf_if_out_cost": 20, "ospf_if_type": "ospf_iftype_pointopoint", "ospf_priority": 2,
				"ospf_intervals": {"hello_interval": 5, "dead_interval": 20, "retransmit_interval": 5, "transmit_delay": 1}}`))
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/ospf_interfaces/"):
			w.Write([]byte(`{}`))
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/areas/"):
			w.Write([]byte(`{"area_type": "stub"}`))
		case r.Method == http.MethodGet:
			w.Write([]byte(`{"admin_router_id": "192.0.2.7", "maximum_paths": 8, "other_config": {"default_metric": 10}}`))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "https://")
}

func TestResourceOspfRouterCreateOnExistingUpdatesIt(t *testing.T) {
	var requests []string
	host := ospfSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_ospf_router"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"instance_tag": 1, "maximum_paths": 8})
	diags := res.CreateContext(context.Background(), d, newSwitchSession(host, "admin", "pwd"))
	if diags.HasError() || len(diags) != 1 {
		t.Fatalf("expected only the already existing warning: %v", diags)
	}
	if d.Id() != "default/1" || d.Get("router_id") != "192.0.2.7" || d.Get("default_metric") != 10 {
		t.Errorf("unexpected state: %v", d.State())
	}
}

func TestResourceOspfInterfaceReadsSettingsFromTheInterface(t *testing.T) {
	var requests []string
	host := ospfSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_ospf_interface"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{
		"instance_tag": 1, "area_id": "0.0.0.0", "interface_name": "1/1/2",
	})
	if diags := res.ReadContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	if d.Get("cost") != 20 || d.Get("type") != "point_to_point" || d.Get("hello_interval") != 5 || d.Get("priority") != 2 {
		t.Errorf("unexpected state: %v", d.State())
	}
}

func TestOspfImportParsesInterfaceNamesWithSlashes(t *testing.T) {
	d := Provider().ResourcesMap["aoscx_ospf_interface"].TestResourceData()
	d.SetId("red/3/0.0.0.1/1/1/2")
	if _, err := importOspfInterface(context.Background(), d, nil); err != nil {
		t.Fatalf("import: %v", err)
	}
	if d.Get("vrf") != "red" || d.Get("instance_tag") != 3 || d.Get("area_id") != "0.0.0.1" || d.Get("interface_name") != "1/1/2" {
		t.Errorf("unexpected state: %v", d.State())
	}

	bad := Provider().ResourcesMap["aoscx_ospf_area"].TestResourceData()
	bad.SetId("default/x/0.0.0.1")
	if _, err := importOspfArea(context.Background(), bad, nil); err == nil {
		t.Error("expected an error for a non numeric instance tag")
	}
}
