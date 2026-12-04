package aoscx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func fakeSwitchWithObjects(t *testing.T) string {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/rest/v10.09/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "abc"})
		w.Header().Set("X-Csrf-Token", "csrf")
	})
	mux.HandleFunc("/rest/v10.09/logout", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/rest/v10.09/system/vlans/10", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"id": 10, "name": "USERS", "description": "User VLAN", "admin": "up"}`))
	})
	mux.HandleFunc("/rest/v10.09/system/vrfs/red", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"name": "red", "rd": "65000:1"}`))
	})
	mux.HandleFunc("/rest/v10.09/system/vrfs/default", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"name": "default", "rd": null}`))
	})
	mux.HandleFunc("/rest/v10.09/system/interfaces/1%2F1%2F1", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"name": "1/1/1", "description": "uplink", "user_config": {"admin": "down", "mtu": 9198, "autoneg": "on", "speeds": "10,100"}, "routing": true}`))
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "https://")
}

func readDataSource(t *testing.T, name string, raw map[string]interface{}, host string) (*schema.ResourceData, bool) {
	t.Helper()
	ds := Provider().DataSourcesMap[name]
	d := schema.TestResourceDataRaw(t, ds.Schema, raw)
	diags := ds.ReadContext(context.Background(), d, newSwitchSession(host, "admin", "pwd"))
	return d, diags.HasError()
}

func TestDataSourceVlanRead(t *testing.T) {
	host := fakeSwitchWithObjects(t)

	d, failed := readDataSource(t, "aoscx_vlan", map[string]interface{}{"vlan_id": 10}, host)
	if failed {
		t.Fatal("unexpected error")
	}
	if d.Id() != "10" || d.Get("name") != "USERS" || d.Get("description") != "User VLAN" || d.Get("admin_state") != "up" {
		t.Fatalf("unexpected state: %v", d.State())
	}
}

func TestDataSourceVlanReadMissing(t *testing.T) {
	host := fakeSwitchWithObjects(t)

	if _, failed := readDataSource(t, "aoscx_vlan", map[string]interface{}{"vlan_id": 99}, host); !failed {
		t.Fatal("a missing VLAN must be an error")
	}
}

func TestDataSourceInterfaceRead(t *testing.T) {
	host := fakeSwitchWithObjects(t)

	d, failed := readDataSource(t, "aoscx_interface", map[string]interface{}{"name": "1/1/1"}, host)
	if failed {
		t.Fatal("unexpected error")
	}
	if d.Id() != "1/1/1" || d.Get("description") != "uplink" || d.Get("mtu") != 9198 || d.Get("autoneg") != "on" || d.Get("routing") != true || d.Get("speeds").(*schema.Set).Len() != 2 {
		t.Fatalf("unexpected state: %v", d.State())
	}
}

func TestDataSourceVrfRead(t *testing.T) {
	host := fakeSwitchWithObjects(t)

	d, failed := readDataSource(t, "aoscx_vrf", map[string]interface{}{"name": "red"}, host)
	if failed {
		t.Fatal("unexpected error")
	}
	if d.Id() != "red" || d.Get("rd") != "65000:1" {
		t.Fatalf("unexpected state: %v", d.State())
	}

	d, failed = readDataSource(t, "aoscx_vrf", map[string]interface{}{"name": "default"}, host)
	if failed || d.Get("rd") != "" {
		t.Fatalf("a VRF without rd must read an empty value: %v", d.State())
	}
}

func TestDataSourceVrfReadMissing(t *testing.T) {
	host := fakeSwitchWithObjects(t)

	if _, failed := readDataSource(t, "aoscx_vrf", map[string]interface{}{"name": "nope"}, host); !failed {
		t.Fatal("a missing VRF must be an error")
	}
}
