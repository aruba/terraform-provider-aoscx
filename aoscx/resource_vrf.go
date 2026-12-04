package aoscx

import (
	"context"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceVrf() *schema.Resource {
	return &schema.Resource{
		Description:   "Resource to configure VRFs on AOS-CX switches.",
		CreateContext: resourceVrfCreate,
		ReadContext:   resourceVrfRead,
		UpdateContext: resourceVrfUpdate,
		DeleteContext: resourceVrfDelete,
		Schema: map[string]*schema.Schema{
			"name": &schema.Schema{
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "Name of the VRF.",
			},
			"rd": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "Route distinguisher of the VRF, in ASN:nn or IPv4:nn format. When not set, the value configured on the switch is kept.",
			},
		},
	}
}

func resourceVrfCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)
	name := d.Get("name").(string)

	tmp_vrf := aoscxgo.Vrf{
		Name: name,
		Rd:   d.Get("rd").(string),
	}

	err := tmp_vrf.Create(sw)

	if materialized := tmp_vrf.GetStatus(); !materialized {

		desired := tmp_vrf

		if get_err := tmp_vrf.Get(sw); get_err != nil {
			diags = append(diags, diag.Errorf("Error in Creating VRF %s: %s", name, err)...)
			return diags
		}

		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "VRF Already Existing",
			Detail:   name,
		})

		// Get overwrites the fields with the values read from the switch;
		// restore the configured ones so the Update below applies them.
		tmp_vrf.Rd = desired.Rd

		if err = tmp_vrf.Update(sw); err != nil {
			diags = append(diags, diag.Errorf("Error in Updating VRF %s: %s", name, err)...)
			return diags
		}
	}

	d.SetId(name)

	return append(diags, resourceVrfRead(ctx, d, m)...)
}

func resourceVrfRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_vrf := aoscxgo.Vrf{
		Name: d.Get("name").(string),
	}

	if err := tmp_vrf.Get(sw); err != nil {
		// Failure in VRF retrieval
		d.SetId("")
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "VRF Not Found",
			Detail:   "VRF Not Found",
		})
		return diags
	}

	d.Set("name", tmp_vrf.Name)
	d.Set("rd", tmp_vrf.Rd)

	return diags
}

func resourceVrfUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_vrf := aoscxgo.Vrf{
		Name: d.Get("name").(string),
	}

	if d.HasChange("rd") {
		tmp_vrf.Rd = d.Get("rd").(string)
	}

	if err := tmp_vrf.Update(sw); err != nil {
		diags = append(diags, diag.Errorf("Error in Updating VRF %s: %s", tmp_vrf.Name, err)...)
		return diags
	}

	return resourceVrfRead(ctx, d, m)
}

func resourceVrfDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_vrf := aoscxgo.Vrf{
		Name: d.Get("name").(string),
	}

	if err := tmp_vrf.Delete(sw); err != nil {
		diags = append(diags, diag.Errorf("Error in Deleting VRF %s: %s", tmp_vrf.Name, err)...)
		return diags
	}

	d.SetId("")
	return nil
}
