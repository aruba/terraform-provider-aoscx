package aoscx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func fakeSwitch(t *testing.T, loginStatus int) (host string, logins, logouts *int32) {
	t.Helper()
	logins, logouts = new(int32), new(int32)
	mux := http.NewServeMux()
	mux.HandleFunc("/rest/v10.09/login", func(w http.ResponseWriter, r *http.Request) {
		if loginStatus == http.StatusOK {
			atomic.AddInt32(logins, 1)
			http.SetCookie(w, &http.Cookie{Name: "id", Value: "abc"})
			w.Header().Set("X-Csrf-Token", "csrf")
		}
		w.WriteHeader(loginStatus)
		w.Write([]byte("Login failed: session limit reached."))
	})
	mux.HandleFunc("/rest/v10.09/logout", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(logouts, 1)
	})
	srv := httptest.NewTLSServer(mux)
	t.Cleanup(srv.Close)
	return strings.TrimPrefix(srv.URL, "https://"), logins, logouts
}

func TestOperationsShareASessionAndLogOut(t *testing.T) {
	host, logins, logouts := fakeSwitch(t, http.StatusOK)
	session := newSwitchSession(host, "admin", "pwd")

	var calls int32
	res := wrapResources(map[string]*schema.Resource{
		"x": {
			ReadContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
				if _, ok := m.(*aoscxgo.Client); !ok {
					t.Errorf("operation must receive *aoscxgo.Client, got %T", m)
				}
				atomic.AddInt32(&calls, 1)
				return nil
			},
		},
	})["x"]

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if diags := res.ReadContext(context.Background(), nil, session); diags.HasError() {
				t.Errorf("unexpected error: %v", diags)
			}
		}()
	}
	wg.Wait()

	if calls != 10 {
		t.Fatalf("expected 10 operations, got %d", calls)
	}
	if *logins == 0 || *logins != *logouts {
		t.Fatalf("every login must be followed by a logout: logins=%d logouts=%d", *logins, *logouts)
	}
	if res.CreateContext != nil || res.UpdateContext != nil || res.DeleteContext != nil {
		t.Fatal("operations that are not defined must stay nil")
	}
}

func TestProviderConfigureReportsLoginFailure(t *testing.T) {
	host, _, _ := fakeSwitch(t, http.StatusUnauthorized)

	d := schema.TestResourceDataRaw(t, Provider().Schema, map[string]interface{}{
		"hostname": host, "username": "admin", "password": "pwd",
	})
	_, diags := providerConfigure(context.Background(), d)

	if !diags.HasError() || !strings.Contains(diags[0].Summary, "session limit reached") {
		t.Fatalf("expected a login error carrying the switch message, got %v", diags)
	}
}

func TestProviderConfigureClosesItsSession(t *testing.T) {
	host, logins, logouts := fakeSwitch(t, http.StatusOK)

	d := schema.TestResourceDataRaw(t, Provider().Schema, map[string]interface{}{
		"hostname": host, "username": "admin", "password": "pwd",
	})
	if _, diags := providerConfigure(context.Background(), d); diags.HasError() {
		t.Fatalf("unexpected error: %v", diags)
	}
	if *logins != 1 || *logouts != 1 {
		t.Fatalf("configure must log in and out once: logins=%d logouts=%d", *logins, *logouts)
	}
}

func TestProviderConfigureUsesTheRestVersion(t *testing.T) {
	host, logins, _ := fakeSwitch(t, http.StatusOK)

	d := schema.TestResourceDataRaw(t, Provider().Schema, map[string]interface{}{
		"hostname": host, "username": "admin", "password": "pwd", "rest_version": "v10.13",
	})
	_, diags := providerConfigure(context.Background(), d)

	if *logins != 0 {
		t.Fatalf("login must use /rest/v10.13, not the default version")
	}
	if !diags.HasError() || !strings.Contains(diags[0].Summary, "REST API version v10.13") {
		t.Fatalf("expected an error naming the unsupported REST version, got %v", diags)
	}
}
