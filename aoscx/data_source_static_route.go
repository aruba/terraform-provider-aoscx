package aoscx

import (
	"context"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func dataSourceStaticRoute() *schema.Resource {
	return &schema.Resource{
		Description: "Data source to read an existing static route on AOS-CX switches.",
		ReadContext: dataSourceStaticRouteRead,
		Schema: map[string]*schema.Schema{
			"vrf": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "default",
				Description: "Name of the VRF of the static route.",
			},
			"prefix": &schema.Schema{
				Type:        schema.TypeString,
				Required:    true,
				Description: "Destination prefix of the static route, for example 10.1.0.0/24.",
			},
			"type": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Type of the route (forward, blackhole or reject).",
			},
			"distance": &schema.Schema{
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "Administrative distance of the next hop.",
			},
			"next_hop_ip_address": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "IPv4 or IPv6 address of the next hop.",
			},
			"next_hop_interface": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Interface through which the next hop can be reached.",
			},
		},
	}
}

func dataSourceStaticRouteRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_route := aoscxgo.StaticRoute{
		Vrf:    d.Get("vrf").(string),
		Prefix: d.Get("prefix").(string),
	}

	if err := tmp_route.Get(sw); err != nil {
		diags = append(diags, diag.Errorf("Error in Reading Static Route %s in VRF %s: %s", tmp_route.Prefix, tmp_route.Vrf, err)...)
		return diags
	}

	d.SetId(staticRouteID(tmp_route.Vrf, tmp_route.Prefix))
	d.Set("type", tmp_route.Type)
	d.Set("distance", tmp_route.Distance)
	d.Set("next_hop_ip_address", tmp_route.NextHopIP)
	d.Set("next_hop_interface", tmp_route.NextHopInterface)

	return diags
}
