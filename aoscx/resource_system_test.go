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

func systemSwitch(t *testing.T, requests *[]string) string {
	t.Helper()
	var mu sync.Mutex
	mux := http.NewServeMux()
	mux.HandleFunc("/rest/v10.09/login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "abc"})
	})
	mux.HandleFunc("/rest/v10.09/logout", func(w http.ResponseWriter, r *http.Request) {})
	mux.HandleFunc("/rest/v10.09/system", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		mu.Lock()
		*requests = append(*requests, r.Method+" "+string(raw))
		mu.Unlock()
		if r.Method == http.MethodGet {
			w.Write([]byte(`{"virtual_mac": "02:00:00:00:00:04", "hostname": "core-1"}`))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "https://")
}

func TestResourceSystemCreateReadsVirtualMac(t *testing.T) {
	var requests []string
	host := systemSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_system"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"virtual_mac": "02:00:00:00:00:04"})
	if diags := res.CreateContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("create: %v", diags)
	}
	if d.Id() != "system" || d.Get("virtual_mac") != "02:00:00:00:00:04" || d.Get("hostname") != "" || requests[0] != `PATCH {"virtual_mac":"02:00:00:00:00:04"}` {
		t.Errorf("unexpected state %v after %v", d.State(), requests)
	}
}

func TestResourceSystemDeleteRemovesVirtualMac(t *testing.T) {
	var requests []string
	host := systemSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_system"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"virtual_mac": "02:00:00:00:00:04"})
	d.SetId("system")
	if diags := res.DeleteContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("delete: %v", diags)
	}
	if len(requests) != 1 || requests[0] != `PATCH {"virtual_mac":null}` {
		t.Errorf("the virtual MAC must be removed: %v", requests)
	}
}

func TestResourceSystemRejectsInvalidMac(t *testing.T) {
	res := Provider().ResourcesMap["aoscx_system"]
	if _, errs := res.Schema["virtual_mac"].ValidateFunc("0200.0000.0004", "virtual_mac"); len(errs) == 0 {
		t.Error("expected an error for a MAC address in the Cisco format")
	}
}

func TestResourceSystemManagesHostname(t *testing.T) {
	var requests []string
	host := systemSwitch(t, &requests)

	res := Provider().ResourcesMap["aoscx_system"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{"hostname": "core-1"})
	if diags := res.CreateContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("create: %v", diags)
	}
	if d.Get("hostname") != "core-1" || requests[0] != `PATCH {"hostname":"core-1","virtual_mac":null}` {
		t.Errorf("unexpected state %v after %v", d.State(), requests)
	}

	requests = nil
	if diags := res.DeleteContext(context.Background(), d, newSwitchSession(host, "admin", "pwd")); diags.HasError() {
		t.Fatalf("delete: %v", diags)
	}
	if len(requests) != 1 || requests[0] != `PATCH {"hostname":null,"virtual_mac":null}` {
		t.Errorf("the hostname must be removed: %v", requests)
	}
}
