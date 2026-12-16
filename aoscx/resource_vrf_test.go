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

// Create on an already existing VRF must apply the configured rd and not
// write back the one read from the switch.
func TestResourceVrfCreateOnExistingVrfAppliesConfiguration(t *testing.T) {
	var mu sync.Mutex
	var patched map[string]interface{}

	mux := http.NewServeMux()
	mux.HandleFunc("/rest/v10.09/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "abc"})
	})
	mux.HandleFunc("/rest/v10.09/logout", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/rest/v10.09/system/vrfs", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	})
	mux.HandleFunc("/rest/v10.09/system/vrfs/red", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPatch {
			raw, _ := io.ReadAll(r.Body)
			mu.Lock()
			json.Unmarshal(raw, &patched)
			mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Write([]byte(`{"name": "red", "rd": "65000:9"}`))
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()

	res := Provider().ResourcesMap["aoscx_vrf"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"name": "red", "rd": "65000:1"})
	session := newSwitchSession(strings.TrimPrefix(srv.URL, "https://"), "admin", "pwd")

	if diags := res.CreateContext(context.Background(), d, session); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}

	mu.Lock()
	defer mu.Unlock()
	if patched["rd"] != "65000:1" {
		t.Fatalf("configured rd must be sent, got %v", patched)
	}
}

func routeTargetSwitch(t *testing.T, requests *[]string) string {
	t.Helper()
	var mu sync.Mutex
	mux := http.NewServeMux()
	record := func(r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		*requests = append(*requests, r.Method+" "+r.URL.Path+" "+string(raw))
		mu.Unlock()
	}
	mux.HandleFunc("/rest/v10.09/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "abc"})
	})
	mux.HandleFunc("/rest/v10.09/logout", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/rest/v10.09/system/vrfs", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		w.WriteHeader(http.StatusCreated)
	})
	mux.HandleFunc("/rest/v10.09/system/vrfs/red", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Write([]byte(`{"name": "red", "rd": "1:1", "evpn_import_route_targets": ["1:1"], "evpn_export_route_targets": []}`))
			return
		}
		record(r)
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/rest/v10.09/system/vrfs/red/vrf_address_families", func(w http.ResponseWriter, r *http.Request) {
		record(r)
		w.WriteHeader(http.StatusCreated)
	})
	mux.HandleFunc("/rest/v10.09/system/vrfs/red/vrf_address_families/ipv4_unicast", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		record(r)
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "https://")
}

func TestResourceVrfCreateConfiguresRouteTargets(t *testing.T) {
	var requests []string
	host := routeTargetSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_vrf"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{
		"name": "red",
		"address_family": []interface{}{
			map[string]interface{}{"address_family": "evpn", "import_route_targets": []interface{}{"1:1"}},
			map[string]interface{}{"address_family": "ipv4_unicast", "export_route_targets": []interface{}{"2:2"}},
		},
	})

	if diags := res.CreateContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}

	all := strings.Join(requests, "\n")
	for _, expected := range []string{
		`PUT /rest/v10.09/system/vrfs/red {"evpn_export_route_targets":[],"evpn_import_route_targets":["1:1"]`,
		`POST /rest/v10.09/system/vrfs/red/vrf_address_families {"address_family":"ipv4_unicast","export_route_targets":["2:2"],"import_route_targets":[]}`,
	} {
		if !strings.Contains(all, expected) {
			t.Errorf("missing request %q in:\n%s", expected, all)
		}
	}
	if blocks := d.Get("address_family").(*schema.Set).Len(); blocks != 1 {
		t.Errorf("only the address families that exist on the switch must be read, got %d", blocks)
	}
}

func TestResourceVrfReadIgnoresUnmanagedFamilies(t *testing.T) {
	var requests []string
	host := routeTargetSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_vrf"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"name": "red"})
	d.SetId("red")

	if diags := res.ReadContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}
	if d.Get("address_family").(*schema.Set).Len() != 0 {
		t.Fatal("route targets that are not in the configuration must not be reported")
	}
}

func TestResourceVrfRejectsDuplicateFamilies(t *testing.T) {
	set := schema.NewSet(schema.HashResource(vrfAddressFamilySchema().Elem.(*schema.Resource)), []interface{}{
		map[string]interface{}{"address_family": "evpn", "import_route_targets": schema.NewSet(schema.HashString, nil), "export_route_targets": schema.NewSet(schema.HashString, nil)},
		map[string]interface{}{"address_family": "evpn", "import_route_targets": schema.NewSet(schema.HashString, []interface{}{"1:1"}), "export_route_targets": schema.NewSet(schema.HashString, nil)},
	})
	if _, err := vrfFamilies(set); err == nil {
		t.Fatal("an address family configured twice must be rejected")
	}
}

func TestResourceVrfImportReadsRouteTargets(t *testing.T) {
	var requests []string
	host := routeTargetSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_vrf"]
	d := res.TestResourceData()
	d.SetId("red")
	out, err := res.Importer.StateContext(context.Background(), d, newSwitchSession(host, "admin", "pwd"))
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if out[0].Get("name") != "red" || out[0].Get("address_family").(*schema.Set).Len() != 1 {
		t.Fatalf("the evpn family with route targets must be imported, got %v", out[0].State())
	}
}

func TestResourceVrfImportUnknownVrf(t *testing.T) {
	host := fakeSwitchWithObjects(t)
	res := Provider().ResourcesMap["aoscx_vrf"]
	d := res.TestResourceData()
	d.SetId("missing")
	if _, err := res.Importer.StateContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); err == nil {
		t.Fatal("an unknown VRF must fail the import")
	}
}
