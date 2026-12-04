package aoscx

import (
	"context"
	"net/http"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

type Aoscx struct {
	hostname     string
	username     string
	password     string
	rest_version string
	cookie       *http.Cookie
}

func Provider() *schema.Provider {
	return &schema.Provider{
		Schema: map[string]*schema.Schema{
			"hostname": {
				Type:        schema.TypeString,
				Required:    true,
				Optional:    false,
				Description: "Hostname/IP address of the AOS-CX switch to connect to",
			},
			"username": {
				Type:        schema.TypeString,
				Optional:    false,
				Required:    true,
				Description: "Username used to authenticate",
			},
			"password": {
				Type:        schema.TypeString,
				Optional:    false,
				Required:    true,
				Description: "Password used to authenticate",
			},
		},
		ResourcesMap: wrapResources(map[string]*schema.Resource{
			"aoscx_vlan":           resourceVlan(),
			"aoscx_interface":      resourceInterface(),
			"aoscx_l2_interface":   resourceL2Interface(),
			"aoscx_l3_interface":   resourceL3Interface(),
			"aoscx_vlan_interface": resourceVlanInterface(),
			"aoscx_full_config":    resourceFullConfig(),
		}),
		ConfigureContextFunc: providerConfigure,
	}
}

func providerConfigure(ctx context.Context, d *schema.ResourceData) (interface{}, diag.Diagnostics) {
	hostname := d.Get("hostname").(string)
	username := d.Get("username").(string)
	password := d.Get("password").(string)

	var diags diag.Diagnostics

	if (hostname != "") && (username != "") && (password != "") {
		session := newSwitchSession(hostname, username, password)

		// Check the credentials now so a bad configuration is reported
		// at once; the session is closed again right away.
		if _, err := session.acquire(); err != nil {
			return nil, diag.FromErr(err)
		}
		session.release()

		return session, diags
	}

	diags = append(diags, diag.Diagnostic{
		Severity: diag.Error,
		Summary:  "Unable to create AOS-CX client",
		Detail:   "Invalid or no values found for hostname, username, password",
	})

	return nil, diags
}
