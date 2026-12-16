package aoscx

import (
	"context"
	"crypto/tls"
	"log"
	"net/http"
	"sync"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// switchSession shares one REST session between concurrent resource operations
// and closes it as soon as no operation is using it. AOS-CX limits the number
// of simultaneous REST sessions, and the SDK offers no hook to log out when the
// provider process ends, so sessions must not outlive the operations.
type switchSession struct {
	mu       sync.Mutex
	hostname string
	username string
	password string
	// restVersion is the REST API version; empty means the aoscxgo default.
	restVersion string
	transport   *http.Transport
	client      *aoscxgo.Client
	users       int
}

func newSwitchSession(hostname, username, password string) *switchSession {
	return &switchSession{
		hostname: hostname,
		username: username,
		password: password,
		transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
}

func (s *switchSession) acquire() (*aoscxgo.Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.client == nil {
		client, err := aoscxgo.Connect(
			&aoscxgo.Client{
				Hostname:  s.hostname,
				Username:  s.username,
				Password:  s.password,
				Version:   s.restVersion,
				Transport: s.transport,
			},
		)
		if err != nil {
			return nil, err
		}
		s.client = client
	}
	s.users++

	return s.client, nil
}

func (s *switchSession) release() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.users--
	if s.users > 0 || s.client == nil {
		return
	}
	if err := s.client.Logout(); err != nil {
		log.Printf("[WARN] unable to log out of switch %s: %s", s.hostname, err)
	}
	s.client = nil
}

type resourceFunc func(context.Context, *schema.ResourceData, interface{}) diag.Diagnostics

// withSession runs a resource operation with a session, passing the
// *aoscxgo.Client to the operation in place of the provider meta value.
func withSession(f resourceFunc) resourceFunc {
	if f == nil {
		return nil
	}
	return func(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
		session := m.(*switchSession)
		sw, err := session.acquire()
		if err != nil {
			return diag.FromErr(err)
		}
		defer session.release()

		return f(ctx, d, sw)
	}
}

func wrapResources(resources map[string]*schema.Resource) map[string]*schema.Resource {
	for _, r := range resources {
		r.CreateContext = schema.CreateContextFunc(withSession(resourceFunc(r.CreateContext)))
		r.ReadContext = schema.ReadContextFunc(withSession(resourceFunc(r.ReadContext)))
		r.UpdateContext = schema.UpdateContextFunc(withSession(resourceFunc(r.UpdateContext)))
		r.DeleteContext = schema.DeleteContextFunc(withSession(resourceFunc(r.DeleteContext)))
	}
	return resources
}

func wrapDataSources(sources map[string]*schema.Resource) map[string]*schema.Resource {
	for _, s := range sources {
		s.ReadContext = schema.ReadContextFunc(withSession(resourceFunc(s.ReadContext)))
	}
	return sources
}
