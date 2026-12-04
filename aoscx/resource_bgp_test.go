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

const bgpRouterPath = "/rest/v10.09/system/vrfs/default/bgp_routers"

// bgpSwitch simulates a switch with a BGP router and a neighbor.
func bgpSwitch(t *testing.T, requests *[]string) string {
	t.Helper()
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("/rest/v10.09/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "abc"})
	})
	mux.HandleFunc("/rest/v10.09/logout", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc(bgpRouterPath, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	})
	mux.HandleFunc(bgpRouterPath+"/", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		*requests = append(*requests, r.Method+" "+r.URL.EscapedPath()+" "+string(raw))
		mu.Unlock()
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/bgp_neighbors/10.0.0.1"):
			w.Write([]byte(`{"remote_as": 65100, "description": "spine", "ebgp_hop_count": 2, "weight": 7,
				"local_interface": {"loopback0": "x"}, "timers": {"keepalive": 10, "holdtime": 30, "connect-retry": 5},
				"activate": {"ipv4-unicast": true, "ipv6-unicast": false, "l2vpn-evpn": true},
				"send_community": {"ipv4-unicast": "none", "ipv6-unicast": "none", "l2vpn-evpn": "both"},
				"route_reflector_client": {"ipv4-unicast": false, "ipv6-unicast": false, "l2vpn-evpn": true}}`))
		case r.Method == http.MethodGet:
			w.Write([]byte(`{"router_id": "1.1.1.1", "maximum_paths": 8, "fast_external_fallover": true,
				"timers": {"keepalive": 60, "holdtime": 180, "connect-retry": 120},
				"networks": {"ipv4-unicast": ["10.0.0.0/24"]}, "redistribute": {"ipv6-unicast": ["connected"]}}`))
		case r.Method == http.MethodPost:
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodPut:
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "https://")
}

func TestResourceBgpRouterCreateReadsBack(t *testing.T) {
	var requests []string
	host := bgpSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_bgp_router"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{
		"asn": 65001, "ipv4_networks": []interface{}{"10.0.0.0/24"},
	})
	if diags := res.CreateContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("create: %v", diags)
	}

	if d.Id() != "default/65001" {
		t.Errorf("unexpected ID %q", d.Id())
	}
	if d.Get("router_id") != "1.1.1.1" || d.Get("maximum_paths") != 8 {
		t.Errorf("settings must be read back: %v", d.State())
	}
	if d.Get("ipv4_networks").(*schema.Set).Len() != 1 || d.Get("ipv6_redistribute").(*schema.Set).Len() != 1 {
		t.Errorf("families must be read back: %v", d.State())
	}
	put := ""
	for _, request := range requests {
		if strings.HasPrefix(request, "PUT") {
			put = request
		}
	}
	if !strings.Contains(put, `"ipv4-unicast":["10.0.0.0/24"]`) {
		t.Errorf("networks must be sent with the switch family name: %s", put)
	}
}

func TestResourceBgpNeighborReadsBack(t *testing.T) {
	var requests []string
	host := bgpSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_bgp_neighbor"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"asn": 65001, "address": "10.0.0.1", "remote_as": 65100})
	d.SetId("default/65001/10.0.0.1")
	if diags := res.ReadContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("read: %v", diags)
	}

	if d.Get("update_source") != "loopback0" || d.Get("ebgp_multihop") != 2 || d.Get("holdtime_timer") != 30 || d.Get("weight") != 7 {
		t.Errorf("unexpected state: %v", d.State())
	}
	families := d.Get("activate_address_families").(*schema.Set)
	if families.Len() != 2 || !families.Contains("l2vpn-evpn") {
		t.Errorf("only the activated families are expected: %v", families.List())
	}
	communities := d.Get("send_community").(map[string]interface{})
	reflected := d.Get("route_reflector_client_address_families").(*schema.Set)
	if len(communities) != 1 || communities["l2vpn-evpn"] != "both" || reflected.Len() != 1 || !reflected.Contains("l2vpn-evpn") {
		t.Errorf("only the families with a setting are expected: %v %v", communities, reflected.List())
	}
}

func TestResourceBgpNeighborRejectsInvalidSendCommunity(t *testing.T) {
	res := Provider().ResourcesMap["aoscx_bgp_neighbor"]
	validate := res.Schema["send_community"].ValidateFunc
	if _, errs := validate(map[string]interface{}{"l2vpn-evpn": "both"}, "send_community"); len(errs) != 0 {
		t.Errorf("unexpected errors: %v", errs)
	}
	for name, value := range map[string]map[string]interface{}{
		"family":    {"evpn": "both"},
		"community": {"l2vpn-evpn": "none"},
	} {
		if _, errs := validate(value, "send_community"); len(errs) == 0 {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestBgpImportRejectsInvalidIDs(t *testing.T) {
	router := Provider().ResourcesMap["aoscx_bgp_router"]
	if _, err := importBgpRouter(context.Background(), router.TestResourceData(), nil); err == nil {
		t.Error("expected an error for an empty router ID")
	}
	d := router.TestResourceData()
	d.SetId("default/abc")
	if _, err := importBgpRouter(context.Background(), d, nil); err == nil {
		t.Error("expected an error for a non numeric AS number")
	}

	neighbor := Provider().ResourcesMap["aoscx_bgp_neighbor"].TestResourceData()
	neighbor.SetId("red/65001/fe80::1")
	if _, err := importBgpNeighbor(context.Background(), neighbor, nil); err != nil {
		t.Fatalf("import: %v", err)
	}
	if neighbor.Get("vrf") != "red" || neighbor.Get("address") != "fe80::1" || neighbor.Get("asn") != 65001 {
		t.Errorf("unexpected state: %v", neighbor.State())
	}
}
