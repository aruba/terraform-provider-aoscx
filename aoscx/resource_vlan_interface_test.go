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

// vlanInterfaceSwitch simulates a switch with the interface vlan190.
func vlanInterfaceSwitch(t *testing.T, requests *[]string) string {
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
		case r.Method != http.MethodGet:
			w.WriteHeader(http.StatusNoContent)
		case strings.HasSuffix(r.URL.Path, "/ip6_addresses"):
			w.Write([]byte(`{}`))
		default:
			w.Write([]byte(`{"description": "svi", "admin": "up", "ip4_address": "10.0.0.1/24", "ip4_address_secondary": [],
				"vrf": {"red": "/x"}, "vsx_virtual_ip4": ["10.0.0.254"], "vsx_virtual_gw_mac_v4": "aa:bb:cc:00:00:01"}`))
		}
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "https://")
}

func TestResourceVlanInterfaceReadsActiveGateway(t *testing.T) {
	var requests []string
	host := vlanInterfaceSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_vlan_interface"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"vlan_id": 190})
	if diags := res.ReadContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("read: %v", diags)
	}
	if d.Get("active_gateway_ip") != "10.0.0.254" || d.Get("active_gateway_mac") != "aa:bb:cc:00:00:01" {
		t.Errorf("unexpected state: %v", d.State())
	}
}

func TestResourceVlanInterfaceUpdatesActiveGateway(t *testing.T) {
	var requests []string
	host := vlanInterfaceSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_vlan_interface"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{
		"vlan_id": 190, "ipv4": []interface{}{"10.0.0.1/24"}, "vrf": "red",
		"active_gateway_ip": "10.0.0.253", "active_gateway_mac": "AA:BB:CC:00:00:02",
	})
	d.SetId("vlanint_190")
	if diags := res.CreateContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("create: %v", diags)
	}

	found := false
	for _, request := range requests {
		if strings.HasPrefix(request, "PUT ") && strings.Contains(request, `"vsx_virtual_ip4":["10.0.0.253"]`) &&
			strings.Contains(request, `"vsx_virtual_gw_mac_v4":"aa:bb:cc:00:00:02"`) {
			found = true
		}
	}
	if !found {
		t.Errorf("the active gateway must be sent with a PUT: %v", requests)
	}
}
