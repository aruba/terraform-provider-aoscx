package aoscx

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

const defaultRestVersion = "v10.09"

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
			"rest_version": {
				Type:         schema.TypeString,
				Optional:     true,
				DefaultFunc:  schema.EnvDefaultFunc("AOSCX_REST_VERSION", defaultRestVersion),
				ValidateFunc: validation.StringMatch(regexp.MustCompile(`^v10\.\d{2}$`), "must be a REST API version such as v10.09"),
				Description: "REST API version used to talk to the switch, for example `v10.13`. " +
					"It must be supported by the switch firmware (`https://<hostname>/rest` lists them). " +
					"Can also be set with the `AOSCX_REST_VERSION` environment variable. " +
					"Defaults to `" + defaultRestVersion + "`, the version the resources are developed and tested with.",
			},
		},
		ResourcesMap: wrapResources(map[string]*schema.Resource{
			"aoscx_vlan":                   resourceVlan(),
			"aoscx_vrf":                    resourceVrf(),
			"aoscx_lag_interface":          resourceLagInterface(),
			"aoscx_static_route":           resourceStaticRoute(),
			"aoscx_bgp_router":             resourceBgpRouter(),
			"aoscx_bgp_neighbor":           resourceBgpNeighbor(),
			"aoscx_ospf_router":            resourceOspfRouter(),
			"aoscx_ospf_area":              resourceOspfArea(),
			"aoscx_ospf_interface":         resourceOspfInterface(),
			"aoscx_vxlan_interface":        resourceVxlanInterface(),
			"aoscx_vni":                    resourceVni(),
			"aoscx_evpn":                   resourceEvpn(),
			"aoscx_system":                 resourceSystem(),
			"aoscx_evpn_vlan":              resourceEvpnVlan(),
			"aoscx_evpn_vlan_aware_bundle": resourceEvpnVlanAwareBundle(),
			"aoscx_vtep_peer":              resourceVtepPeer(),
			"aoscx_interface":              resourceInterface(),
			"aoscx_l2_interface":           resourceL2Interface(),
			"aoscx_l3_interface":           resourceL3Interface(),
			"aoscx_vlan_interface":         resourceVlanInterface(),
			"aoscx_port_access_role":       resourcePortAccessRole(),
			"aoscx_aaa":                    resourceAaa(),
			"aoscx_aaa_accounting":         resourceAaaAccounting(),
			"aoscx_aaa_server_group":       resourceAaaServerGroup(),
			"aoscx_aaa_server_group_prio":  resourceAaaServerGroupPrio(),
			"aoscx_radius_server":          resourceRadiusServer(),
			"aoscx_tacacs_server":          resourceTacacsServer(),
			"aoscx_port_access":            resourcePortAccess(),
			"aoscx_port_access_interface":  resourcePortAccessInterface(),
			"aoscx_port_access_auth":       resourcePortAccessAuth(),
			"aoscx_vsx":                    resourceVsx(),
			"aoscx_full_config":            resourceFullConfig(),
		}),
		DataSourcesMap: wrapDataSources(map[string]*schema.Resource{
			"aoscx_vlan":          dataSourceVlan(),
			"aoscx_vrf":           dataSourceVrf(),
			"aoscx_lag_interface": dataSourceLagInterface(),
			"aoscx_static_route":  dataSourceStaticRoute(),
			"aoscx_bgp_router":    dataSourceBgpRouter(),
			"aoscx_bgp_neighbor":  dataSourceBgpNeighbor(),
			"aoscx_interface":     dataSourceInterface(),
		}),
		ConfigureContextFunc: providerConfigure,
	}
}

func providerConfigure(ctx context.Context, d *schema.ResourceData) (interface{}, diag.Diagnostics) {
	hostname := d.Get("hostname").(string)
	username := d.Get("username").(string)
	password := d.Get("password").(string)
	restVersion := d.Get("rest_version").(string)

	var diags diag.Diagnostics

	if (hostname != "") && (username != "") && (password != "") {
		session := newSwitchSession(hostname, username, password)
		session.restVersion = restVersion

		// Check the credentials now so a bad configuration is reported
		// at once; the session is closed again right away.
		if _, err := session.acquire(); err != nil {
			if strings.Contains(err.Error(), "404") {
				return nil, diag.FromErr(fmt.Errorf("%w (check that the switch supports REST API version %s: https://%s/rest lists the supported versions)", err, restVersion, hostname))
			}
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
