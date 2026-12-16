package aoscx

import (
	"context"
	"strconv"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func dataSourceVlan() *schema.Resource {
	return &schema.Resource{
		Description: "Data source to read an existing VLAN on AOS-CX switches.",
		ReadContext: dataSourceVlanRead,
		Schema: map[string]*schema.Schema{
			"vlan_id": &schema.Schema{
				Type:        schema.TypeInt,
				Required:    true,
				Description: "VLAN ID of the VLAN to read.",
			},
			"name": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Name of the VLAN.",
			},
			"description": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Description of the VLAN.",
			},
			"admin_state": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Administrative state of the VLAN (up or down).",
			},
		},
	}
}

func dataSourceVlanRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_vlan := aoscxgo.Vlan{
		VlanId: d.Get("vlan_id").(int),
	}

	if err := tmp_vlan.Get(sw); err != nil {
		diags = append(diags, diag.Errorf("Error in Reading VLAN %d: %s", tmp_vlan.VlanId, err)...)
		return diags
	}

	d.SetId(strconv.Itoa(tmp_vlan.VlanId))
	d.Set("name", tmp_vlan.Name)
	d.Set("description", tmp_vlan.Description)
	d.Set("admin_state", tmp_vlan.AdminState)

	return diags
}
