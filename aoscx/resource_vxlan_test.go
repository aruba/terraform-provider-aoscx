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

// vxlanSwitch simulates a switch where the VXLAN objects already exist.
func vxlanSwitch(t *testing.T, requests *[]string) string {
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
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/tunnel_endpoints/"):
			w.Write([]byte(`{"network_id": {"vxlan_vni,20": "/x", "vxlan_vni,10": "/y"}}`))
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/virtual_network_ids/"):
			w.Write([]byte(`{"interface": {"vxlan1": "/x"}, "vlan": null, "vrf": {"red": "/y"}, "routing": true}`))
		case r.Method == http.MethodGet:
			w.Write([]byte(`{"type": "vxlan", "admin": "up", "description": "vtep", "inter_vxlan_bridging_mode": "static-evpn",
				"options": {"local_ip": "192.0.2.4", "vxlan_dest_udp_port": "4790"}}`))
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "https://")
}

func TestResourceVxlanInterfaceCreateOnExistingUpdatesIt(t *testing.T) {
	var requests []string
	host := vxlanSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_vxlan_interface"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"source_ip": "192.0.2.4"})
	diags := res.CreateContext(context.Background(), d, newSwitchSession(host, "admin", "pwd"))
	if diags.HasError() || len(diags) != 1 {
		t.Fatalf("expected only the already existing warning: %v", diags)
	}
	if d.Id() != "vxlan1" || d.Get("dest_udp_port") != 4790 || d.Get("inter_vxlan_bridging_mode") != "static-evpn" || d.Get("description") != "vtep" {
		t.Errorf("unexpected state: %v", d.State())
	}
}

func TestResourceVniReadsLayer3Mapping(t *testing.T) {
	var requests []string
	host := vxlanSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_vni"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"vni_id": 12000, "vrf": "red"})
	if diags := res.ReadContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	if d.Get("vrf") != "red" || d.Get("routing") != true || d.Get("interface") != "vxlan1" {
		t.Errorf("unexpected state: %v", d.State())
	}
}

func TestResourceVtepPeerReadsVnis(t *testing.T) {
	var requests []string
	host := vxlanSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_vtep_peer"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"destination": "192.0.2.9", "vni_ids": []interface{}{10}})
	if diags := res.ReadContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	if ids := d.Get("vni_ids").(*schema.Set); ids.Len() != 2 || !ids.Contains(20) {
		t.Errorf("unexpected state: %v", d.State())
	}
}

func TestImportVtepPeerRejectsBadID(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceVtepPeer().Schema, map[string]interface{}{})
	d.SetId("vxlan1/192.0.2.9")
	if _, err := importVtepPeer(context.Background(), d, nil); err == nil {
		t.Error("an import ID without VRF must be rejected")
	}
}
