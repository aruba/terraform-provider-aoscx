package aoscx

import (
	"context"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func dataSourceLagInterface() *schema.Resource {
	return &schema.Resource{
		Description: "Data source to read an existing LAG interface on AOS-CX switches.",
		ReadContext: dataSourceLagInterfaceRead,
		Schema: map[string]*schema.Schema{
			"name": &schema.Schema{
				Type:        schema.TypeString,
				Required:    true,
				Description: "Name of the LAG interface to read, for example lag1.",
			},
			"description": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Description of the LAG interface.",
			},
			"admin_state": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Administrative state of the LAG interface (up or down).",
			},
			"interfaces": &schema.Schema{
				Type:        schema.TypeSet,
				Computed:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "Names of the member interfaces of the LAG.",
			},
			"lacp_mode": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "LACP mode of the LAG (active, passive or disabled).",
			},
			"lacp_rate": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "LACP rate of the LAG (slow or fast).",
			},
			"multi_chassis": &schema.Schema{
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Whether the LAG is a multi-chassis LAG (MCLAG).",
			},
			"static_multi_chassis": &schema.Schema{
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Whether the multi-chassis LAG is static, that is without LACP.",
			},
			"lacp_fallback": &schema.Schema{
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Whether LACP fallback is enabled.",
			},
		},
	}
}

func dataSourceLagInterfaceRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_lag := aoscxgo.Lag{
		Name: d.Get("name").(string),
	}

	if err := tmp_lag.Get(sw); err != nil {
		diags = append(diags, diag.Errorf("Error in Reading LAG Interface %s: %s", tmp_lag.Name, err)...)
		return diags
	}

	d.SetId(tmp_lag.Name)
	d.Set("name", tmp_lag.Name)
	d.Set("description", tmp_lag.Description)
	d.Set("admin_state", tmp_lag.AdminState)
	d.Set("interfaces", tmp_lag.Interfaces)
	d.Set("lacp_mode", tmp_lag.LacpMode)
	d.Set("lacp_rate", tmp_lag.LacpRate)
	d.Set("multi_chassis", *tmp_lag.MultiChassis)
	d.Set("static_multi_chassis", tmp_lag.StaticMultiChassis)
	d.Set("lacp_fallback", *tmp_lag.LacpFallback)

	return diags
}
