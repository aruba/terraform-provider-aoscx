package aoscx

import (
	"context"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func dataSourceBgpRouter() *schema.Resource {
	computedSet := func(description string) *schema.Schema {
		return &schema.Schema{
			Type:        schema.TypeSet,
			Computed:    true,
			Elem:        &schema.Schema{Type: schema.TypeString},
			Description: description,
		}
	}
	computedInt := func(description string) *schema.Schema {
		return &schema.Schema{Type: schema.TypeInt, Computed: true, Description: description}
	}
	computedBool := func(description string) *schema.Schema {
		return &schema.Schema{Type: schema.TypeBool, Computed: true, Description: description}
	}

	return &schema.Resource{
		Description: "Data source to read an existing BGP router on AOS-CX switches.",
		ReadContext: dataSourceBgpRouterRead,
		Schema: map[string]*schema.Schema{
			"vrf": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "default",
				Description: "Name of the VRF of the BGP router.",
			},
			"asn": &schema.Schema{
				Type:        schema.TypeInt,
				Required:    true,
				Description: "AS number of the BGP router.",
			},
			"router_id":              &schema.Schema{Type: schema.TypeString, Computed: true, Description: "BGP router ID."},
			"maximum_paths":          computedInt("Maximum number of equal cost paths used for a prefix."),
			"log_neighbor_changes":   computedBool("Whether the changes of state of the neighbors are logged."),
			"fast_external_fallover": computedBool("Whether the sessions of the directly connected eBGP neighbors are reset when their link goes down."),
			"deterministic_med":      computedBool("Whether the MED of the paths of a same AS is compared."),
			"always_compare_med":     computedBool("Whether the MED of the paths from different ASes is compared."),
			"keepalive_timer":        computedInt("Default keepalive interval of the sessions, in seconds."),
			"holdtime_timer":         computedInt("Default hold time of the sessions, in seconds."),
			"ipv4_networks":          computedSet("IPv4 prefixes advertised by the router."),
			"ipv6_networks":          computedSet("IPv6 prefixes advertised by the router."),
			"ipv4_redistribute":      computedSet("Route sources redistributed in the IPv4 unicast address family."),
			"ipv6_redistribute":      computedSet("Route sources redistributed in the IPv6 unicast address family."),
		},
	}
}

func dataSourceBgpRouterRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_router := aoscxgo.BgpRouter{
		Vrf: d.Get("vrf").(string),
		Asn: d.Get("asn").(int),
	}

	if err := tmp_router.Get(sw); err != nil {
		diags = append(diags, diag.Errorf("Error in Reading BGP Router %d in VRF %s: %s", tmp_router.Asn, tmp_router.Vrf, err)...)
		return diags
	}

	d.SetId(bgpRouterID(tmp_router.Vrf, tmp_router.Asn))
	bgpRouterToData(d, &tmp_router)

	return diags
}
