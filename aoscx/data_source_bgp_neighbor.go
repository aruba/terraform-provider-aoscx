package aoscx

import (
	"context"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func dataSourceBgpNeighbor() *schema.Resource {
	computed := func(t schema.ValueType, description string) *schema.Schema {
		return &schema.Schema{Type: t, Computed: true, Description: description}
	}

	return &schema.Resource{
		Description: "Data source to read an existing BGP neighbor on AOS-CX switches. The password is not available.",
		ReadContext: dataSourceBgpNeighborRead,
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
				Description: "AS number of the BGP router of the neighbor.",
			},
			"address": &schema.Schema{
				Type:        schema.TypeString,
				Required:    true,
				Description: "IPv4 or IPv6 address of the neighbor.",
			},
			"remote_as":           computed(schema.TypeInt, "AS number of the neighbor."),
			"description":         computed(schema.TypeString, "Description of the neighbor."),
			"update_source":       computed(schema.TypeString, "Name of the interface used as source of the session."),
			"ebgp_multihop":       computed(schema.TypeInt, "Maximum number of hops to an eBGP neighbor."),
			"shutdown":            computed(schema.TypeBool, "Whether the neighbor is administratively shut down."),
			"passive":             computed(schema.TypeBool, "Whether the neighbor only accepts the session."),
			"remove_private_as":   computed(schema.TypeBool, "Whether the private AS numbers are removed from the paths sent to the neighbor."),
			"weight":              computed(schema.TypeInt, "Default weight of the routes received from the neighbor."),
			"keepalive_timer":     computed(schema.TypeInt, "Keepalive interval of the session, in seconds."),
			"holdtime_timer":      computed(schema.TypeInt, "Hold time of the session, in seconds."),
			"connect_retry_timer": computed(schema.TypeInt, "Connect retry interval of the session, in seconds."),
			"activate_address_families": &schema.Schema{
				Type:        schema.TypeSet,
				Computed:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "Address families in which the neighbor is activated.",
			},
			"send_community": &schema.Schema{
				Type:        schema.TypeMap,
				Computed:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "Communities sent to the neighbor, per address family. The families that send no community are not listed.",
			},
			"route_reflector_client_address_families": &schema.Schema{
				Type:        schema.TypeSet,
				Computed:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "Address families in which the neighbor is a route reflector client.",
			},
		},
	}
}

func dataSourceBgpNeighborRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_neighbor := aoscxgo.BgpNeighbor{
		Vrf:     d.Get("vrf").(string),
		Asn:     d.Get("asn").(int),
		Address: d.Get("address").(string),
	}

	if err := tmp_neighbor.Get(sw); err != nil {
		diags = append(diags, diag.Errorf("Error in Reading BGP Neighbor %s in VRF %s: %s", tmp_neighbor.Address, tmp_neighbor.Vrf, err)...)
		return diags
	}

	d.SetId(bgpNeighborID(tmp_neighbor.Vrf, tmp_neighbor.Asn, tmp_neighbor.Address))
	bgpNeighborToData(d, &tmp_neighbor)

	return diags
}
