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
			"autoneg": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Configured auto-negotiation state of the interface (on or off). Empty when it is not configured.",
			},
			"duplex": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Configured duplex mode of the interface (full or half). Empty when it is not configured.",
			},
			"speeds": &schema.Schema{
				Type:        schema.TypeSet,
				Computed:    true,
				Elem:        &schema.Schema{Type: schema.TypeInt},
				Description: "Configured speeds of the interface in megabits per second.",
			},
			"routing": &schema.Schema{
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Whether the interface is routed (L3) or bridged (L2). Use aoscx_l3_interface or aoscx_l2_interface to change it.",
			},
			"eee": &schema.Schema{
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Whether Energy Efficient Ethernet is enabled on the interface.",
			},
			"error_control": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Forward error correction (FEC) mode of the interface.",
			},
			"speed_downshift": &schema.Schema{
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Whether speed downshift is enabled on the interface.",
			},
			"udld_enable": &schema.Schema{
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Whether UDLD is enabled on the interface.",
			},
			"udld_interval": &schema.Schema{
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "UDLD probe interval, in milliseconds.",
			},
			"udld_retries": &schema.Schema{
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "Number of UDLD retries before the port is marked down.",
			},
			"loop_protect_enable": &schema.Schema{
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Whether loop protection is enabled on the interface.",
			},
			"loop_protect_action": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Action taken when a loop is detected.",
			},
			"urpf_check": &schema.Schema{
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Unicast Reverse Path Forwarding mode of the interface.",
			},
			"ip_mtu": &schema.Schema{
				Type:        schema.TypeInt,
				Computed:    true,
				Description: "IP MTU of the interface, in bytes.",
			},
			"sflow_enabled": &schema.Schema{
				Type:        schema.TypeBool,
				Computed:    true,
				Description: "Whether sFlow sampling is enabled on the interface.",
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
	d.Set("routing", tmp_int.Routing)
	setInterfaceOptions(d, &tmp_int)
	d.Set("autoneg", tmp_int.Autoneg)
	d.Set("duplex", tmp_int.Duplex)
	d.Set("speeds", tmp_int.Speeds)

	return diags
}
