package aoscx

import (
	"context"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func dataSourceVrf() *schema.Resource {
	return &schema.Resource{
		Description: "Data source to read an existing VRF on AOS-CX switches.",
		ReadContext: dataSourceVrfRead,
		Schema: map[string]*schema.Schema{
			"name": &schema.Schema{
				Type:        schema.TypeString,
				Required:    true,
				Description: "Name of the VRF to read, for example default.",
			},
			"rd": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Route distinguisher of the VRF. Empty when it is not configured.",
			},
			"address_family": &schema.Schema{
				Type:        schema.TypeList,
				Computed:    true,
				Description: "Address families of the VRF that have route targets.",
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"address_family": &schema.Schema{
							Type:        schema.TypeString,
							Computed:    true,
							Description: "Address family (evpn, ipv4_unicast or ipv6_unicast).",
						},
						"import_route_targets": &schema.Schema{
							Type:        schema.TypeSet,
							Computed:    true,
							Elem:        &schema.Schema{Type: schema.TypeString},
							Description: "Route targets imported by the address family.",
						},
						"export_route_targets": &schema.Schema{
							Type:        schema.TypeSet,
							Computed:    true,
							Elem:        &schema.Schema{Type: schema.TypeString},
							Description: "Route targets exported by the address family.",
						},
					},
				},
			},
		},
	}
}

func dataSourceVrfRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_vrf := aoscxgo.Vrf{
		Name: d.Get("name").(string),
	}

	if err := tmp_vrf.Get(sw); err != nil {
		diags = append(diags, diag.Errorf("Error in Reading VRF %s: %s", tmp_vrf.Name, err)...)
		return diags
	}

	d.SetId(tmp_vrf.Name)
	d.Set("name", tmp_vrf.Name)
	d.Set("rd", tmp_vrf.Rd)

	all := map[string]vrfFamily{vrfEvpnFamily: {}, "ipv4_unicast": {}, "ipv6_unicast": {}}
	families := []interface{}{}
	for _, family := range readVrfFamilies(sw, &tmp_vrf, all) {
		block := family.(map[string]interface{})
		if len(block["import_route_targets"].([]interface{}))+len(block["export_route_targets"].([]interface{})) > 0 {
			families = append(families, block)
		}
	}
	d.Set("address_family", families)

	return diags
}
