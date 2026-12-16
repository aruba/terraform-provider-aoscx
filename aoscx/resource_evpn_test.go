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

// evpnSwitch simulates a switch where the EVPN objects already exist.
func evpnSwitch(t *testing.T, requests *[]string) string {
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
		case r.Method == http.MethodPut:
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/system/evpn"):
			w.Write([]byte(`{"arp_suppression_enable": true, "mac_move_count": 7, "mac_move_timer": 100, "redistribute": {"local-mac": true, "local-svi": false}}`))
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/evpn_vlan_aware_bundles/"):
			w.Write([]byte(`{"bundle_name": "B", "rd": "65001:5", "disable": false, "import_route_targets": ["65001:1"],
				"redistribute": {"host-route": true, "type-5": false}, "vlan_ethernet_tags": {"/rest/v10.09/system/vlans/998": 6}}`))
		case r.Method == http.MethodGet:
			w.Write([]byte(`{"vlan": "190", "rd": "auto", "import_route_targets": ["auto"], "export_route_targets": ["auto"],
				"arp_suppression_config": "enable", "nd_suppression_config": null, "arp_suppression_ip_exemption": ["10.0.0.2", "10.0.0.1"],
				"redistribute": {"host-route": true, "type-5": false}}`))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "https://")
}

func TestResourceEvpnReadsGlobalSettings(t *testing.T) {
	var requests []string
	host := evpnSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_evpn"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{})
	if diags := res.CreateContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("create: %v", diags)
	}
	if d.Id() != "evpn" || d.Get("mac_move_count") != 7 || d.Get("arp_suppression_enable") != true || d.Get("redistribute_local_mac") != true {
		t.Errorf("unexpected state: %v", d.State())
	}
}

func TestResourceEvpnVlanCreateOnExistingReplacesLists(t *testing.T) {
	var requests []string
	host := evpnSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_evpn_vlan"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"vlan_id": 190})
	diags := res.CreateContext(context.Background(), d, newSwitchSession(host, "admin", "pwd"))
	if diags.HasError() || len(diags) != 1 {
		t.Fatalf("expected only the already existing warning: %v", diags)
	}
	if d.Id() != "190" || d.Get("rd") != "auto" || d.Get("arp_suppression") != "enable" || d.Get("nd_suppression") != "global" {
		t.Errorf("unexpected state: %v", d.State())
	}
	if exempt := d.Get("arp_suppression_exclude").(*schema.Set); exempt.Len() != 2 || !exempt.Contains("10.0.0.1") {
		t.Errorf("unexpected exemptions: %v", d.State())
	}
	puts := 0
	for _, request := range requests {
		if strings.HasPrefix(request, "PUT /rest/v10.09/system/evpn/evpn_vlans/190 ") {
			puts++
		}
	}
	if puts != 1 {
		t.Errorf("expected one PUT to replace the lists: %v", requests)
	}
}

func TestResourceEvpnBundleReadsVlanTags(t *testing.T) {
	var requests []string
	host := evpnSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_evpn_vlan_aware_bundle"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"bundle_name": "B"})
	if diags := res.ReadContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	tags := d.Get("vlan_ethernet_tags").(map[string]interface{})
	if tags["998"] != 6 || d.Get("rd") != "65001:5" || d.Get("redistribute_host_route") != true {
		t.Errorf("unexpected state: %v", d.State())
	}
}

func TestResourceEvpnBundleRejectsInvalidVlanTag(t *testing.T) {
	res := Provider().ResourcesMap["aoscx_evpn_vlan_aware_bundle"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{
		"bundle_name": "B", "vlan_ethernet_tags": map[string]interface{}{"abc": 1},
	})
	if _, err := evpnBundleFromData(d); err == nil {
		t.Error("a VLAN key that is not a number must be rejected")
	}
}
