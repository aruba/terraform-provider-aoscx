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
