package aoscx

import (
	"context"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func dataSourceInterface() *schema.Resource {
	return &schema.Resource{
		Description: "Data source to read an existing interface on AOS-CX switches.",
		ReadContext: dataSourceInterfaceRead,
		Schema: map[string]*schema.Schema{
			"name": &schema.Schema{
				Type:        schema.TypeString,
				Required:    true,
				Description: "Name of the interface to read, for example 1/1/1.",
			},
			"description": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Description of the interface.",
			},
			"mtu": &schema.Schema{
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "Maximum transmission unit of the interface, in bytes.",
			},
			"admin_state": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Configured administrative state of the interface (up or down). Empty when it is not configured.",
			},
		},
	}
}

func dataSourceInterfaceRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_int := aoscxgo.Interface{
		Name: d.Get("name").(string),
	}

	if err := tmp_int.Get(sw); err != nil {
		diags = append(diags, diag.Errorf("Error in Reading Interface %s: %s", tmp_int.Name, err)...)
		return diags
	}

	d.SetId(tmp_int.Name)
	d.Set("description", tmp_int.Description)
	d.Set("admin_state", tmp_int.AdminState)
	d.Set("mtu", tmp_int.Mtu)

	return diags
}
