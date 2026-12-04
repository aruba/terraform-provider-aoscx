package aoscx

import (
	"context"
	"fmt"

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
		Importer: &schema.ResourceImporter{
			StateContext: importVrf,
		},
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
			"address_family": vrfAddressFamilySchema(),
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
		// Route targets are applied with the address_family blocks.
		tmp_vrf.EvpnImportRouteTargets = nil
		tmp_vrf.EvpnExportRouteTargets = nil

		if err = tmp_vrf.Update(sw); err != nil {
			diags = append(diags, diag.Errorf("Error in Updating VRF %s: %s", name, err)...)
			return diags
		}
	}

	desired, err := vrfFamilies(d.Get("address_family"))
	if err == nil {
		err = applyVrfFamilies(sw, name, nil, desired)
	}
	if err != nil {
		d.SetId(name)
		diags = append(diags, diag.Errorf("Error in Configuring VRF %s: %s", name, err)...)
		return diags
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

	managed, _ := vrfFamilies(d.Get("address_family"))
	d.Set("address_family", readVrfFamilies(sw, &tmp_vrf, managed))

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

	if d.HasChange("address_family") {
		before, after := d.GetChange("address_family")
		old, _ := vrfFamilies(before)
		desired, err := vrfFamilies(after)
		if err == nil {
			err = applyVrfFamilies(sw, tmp_vrf.Name, old, desired)
		}
		if err != nil {
			diags = append(diags, diag.Errorf("Error in Configuring VRF %s: %s", tmp_vrf.Name, err)...)
			return diags
		}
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

// importVrf imports a VRF by name, with the address families that have route
// targets so that they are managed after the import.
func importVrf(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	if d.Id() == "" {
		return nil, fmt.Errorf("an import ID is required")
	}
	session := m.(*switchSession)
	sw, err := session.acquire()
	if err != nil {
		return nil, err
	}
	defer session.release()

	tmp_vrf := aoscxgo.Vrf{Name: d.Id()}
	if err := tmp_vrf.Get(sw); err != nil {
		return nil, fmt.Errorf("VRF %s not found: %s", d.Id(), err)
	}
	if err := d.Set("name", d.Id()); err != nil {
		return nil, err
	}
	if err := d.Set("address_family", vrfFamiliesWithTargets(sw, &tmp_vrf)); err != nil {
		return nil, err
	}
	return []*schema.ResourceData{d}, nil
}
