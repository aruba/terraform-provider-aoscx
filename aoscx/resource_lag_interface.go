package aoscx

import (
	"context"
	"regexp"
	"sort"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

var lagNamePattern = regexp.MustCompile(`^lag[0-9]+$`)

func resourceLagInterface() *schema.Resource {
	return &schema.Resource{
		Description:   "Resource to configure LAG interfaces on AOS-CX switches. Use aoscx_l2_interface or aoscx_l3_interface with the LAG name to configure its VLANs or IP addresses.",
		CreateContext: resourceLagInterfaceCreate,
		ReadContext:   resourceLagInterfaceRead,
		UpdateContext: resourceLagInterfaceUpdate,
		DeleteContext: resourceLagInterfaceDelete,
		Importer:      importByName("name"),
		Schema: map[string]*schema.Schema{
			"name": &schema.Schema{
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validation.StringMatch(lagNamePattern, "must be lag followed by the LAG ID, for example lag1"),
				Description:  "Name of the LAG interface, for example lag1. The ID must be supported by the hardware.",
			},
			"description": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Description of the LAG interface.",
			},
			"admin_state": &schema.Schema{
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.StringInSlice([]string{"up", "down"}, false),
				Description:  "Administrative state of the LAG interface (up or down). When not set, the value configured on the switch is kept.",
			},
			"interfaces": &schema.Schema{
				Type:        schema.TypeSet,
				Optional:    true,
				Computed:    true,
				Elem:        &schema.Schema{Type: schema.TypeString},
				Description: "Names of the member interfaces of the LAG, for example 1/1/1. Members removed from the set are removed from the LAG, but keep their configuration. When not set, the members configured on the switch are kept.",
			},
			"lacp_mode": &schema.Schema{
				Type:          schema.TypeString,
				Optional:      true,
				Computed:      true,
				ValidateFunc:  validation.StringInSlice([]string{"active", "passive", "disabled"}, false),
				ConflictsWith: []string{"multi_chassis"},
				Description:   "LACP mode of the LAG (active, passive or disabled). Cannot be set on a multi-chassis LAG, which is always active unless it is static.",
			},
			"lacp_rate": &schema.Schema{
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.StringInSlice([]string{"slow", "fast"}, false),
				Description:  "LACP rate of the LAG (slow, one LACPDU every 30 seconds, or fast, one every second). It cannot be set when the LACP mode is disabled.",
			},
			"multi_chassis": &schema.Schema{
				Type:          schema.TypeBool,
				Optional:      true,
				Computed:      true,
				ForceNew:      true,
				ConflictsWith: []string{"lacp_mode"},
				Description:   "Whether the LAG is a multi-chassis LAG (MCLAG). It can only be set when the LAG is created.",
			},
			"static_multi_chassis": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				ForceNew:    true,
				Description: "Whether the multi-chassis LAG is static, that is without LACP. Ignored when multi_chassis is not set. It can only be set when the LAG is created.",
			},
			"lacp_fallback": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Whether LACP fallback is enabled. It cannot be enabled on a static LAG.",
			},
		},
	}
}

// changedBool returns the value of the boolean attribute when it is
// enabled, or when it was changed to disabled.
func changedBool(d *schema.ResourceData, key string) *bool {
	value := d.Get(key).(bool)
	if value || d.HasChange(key) {
		return &value
	}
	return nil
}

func lagMembers(d *schema.ResourceData) []string {
	members := []string{}
	for _, member := range d.Get("interfaces").(*schema.Set).List() {
		members = append(members, member.(string))
	}
	sort.Strings(members)
	return members
}

// createMembers returns nil when no member is configured, so that the members
// of an already existing LAG are kept.
func createMembers(d *schema.ResourceData) []string {
	if _, ok := d.GetOk("interfaces"); !ok {
		return nil
	}
	return lagMembers(d)
}

func resourceLagInterfaceCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)
	name := d.Get("name").(string)

	tmp_lag := aoscxgo.Lag{
		Name:               name,
		Description:        d.Get("description").(string),
		AdminState:         d.Get("admin_state").(string),
		Interfaces:         createMembers(d),
		LacpMode:           d.Get("lacp_mode").(string),
		LacpRate:           d.Get("lacp_rate").(string),
		MultiChassis:       changedBool(d, "multi_chassis"),
		LacpFallback:       changedBool(d, "lacp_fallback"),
		StaticMultiChassis: d.Get("static_multi_chassis").(bool),
	}

	desired := tmp_lag

	err := tmp_lag.Create(sw)

	if materialized := tmp_lag.GetStatus(); !materialized {

		if get_err := tmp_lag.Get(sw); get_err != nil {
			diags = append(diags, diag.Errorf("Error in Creating LAG Interface %s: %s", name, err)...)
			return diags
		}

		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "LAG Interface Already Existing",
			Detail:   name,
		})

		// The configured values are applied on top of the existing LAG.
		if err = desired.Update(sw); err != nil {
			diags = append(diags, diag.Errorf("Error in Updating LAG Interface %s: %s", name, err)...)
			return diags
		}
	}

	d.SetId(name)

	return append(diags, resourceLagInterfaceRead(ctx, d, m)...)
}

func resourceLagInterfaceRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_lag := aoscxgo.Lag{
		Name: d.Get("name").(string),
	}

	if err := tmp_lag.Get(sw); err != nil {
		// Failure in LAG retrieval
		d.SetId("")
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "LAG Interface Not Found",
			Detail:   "LAG Interface Not Found",
		})
		return diags
	}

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

func resourceLagInterfaceUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_lag := aoscxgo.Lag{
		Name: d.Get("name").(string),
	}

	if d.HasChange("description") {
		tmp_lag.Description = d.Get("description").(string)
	}
	if d.HasChange("admin_state") {
		tmp_lag.AdminState = d.Get("admin_state").(string)
	}
	if d.HasChange("interfaces") {
		tmp_lag.Interfaces = lagMembers(d)
	}
	if d.HasChange("lacp_mode") {
		tmp_lag.LacpMode = d.Get("lacp_mode").(string)
	}
	if d.HasChange("lacp_rate") {
		tmp_lag.LacpRate = d.Get("lacp_rate").(string)
	}
	if d.HasChange("lacp_fallback") {
		fallback := d.Get("lacp_fallback").(bool)
		tmp_lag.LacpFallback = &fallback
	}

	if err := tmp_lag.Update(sw); err != nil {
		diags = append(diags, diag.Errorf("Error in Updating LAG Interface %s: %s", tmp_lag.Name, err)...)
		return diags
	}

	return resourceLagInterfaceRead(ctx, d, m)
}

func resourceLagInterfaceDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_lag := aoscxgo.Lag{
		Name: d.Get("name").(string),
	}

	if err := tmp_lag.Delete(sw); err != nil {
		diags = append(diags, diag.Errorf("Error in Deleting LAG Interface %s: %s", tmp_lag.Name, err)...)
		return diags
	}

	d.SetId("")
	return nil
}
