package aoscx

import (
	"context"
	"sort"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceInterface() *schema.Resource {
	r := &schema.Resource{
		Description:   "Resource to configure interfaces physical attributes on AOS-CX switches.",
		CreateContext: resourceInterfaceCreate,
		ReadContext:   resourceInterfaceRead,
		UpdateContext: resourceInterfaceUpdate,
		DeleteContext: resourceInterfaceDelete,
		Importer:      importByName("name"),

		Schema: map[string]*schema.Schema{
			"name": &schema.Schema{
				Type:     schema.TypeString,
				Required: true,
			},
			"description": &schema.Schema{
				Type:     schema.TypeString,
				Required: false,
				Optional: true,
			},
			"admin_state": &schema.Schema{
				Type:         schema.TypeString,
				Required:     false,
				Default:      "up",
				Optional:     true,
				ValidateFunc: validation.StringInSlice([]string{"up", "down"}, true),
			},
			"mtu": &schema.Schema{
				Type:         schema.TypeInt,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.IntAtLeast(1),
				Description:  "Maximum transmission unit of the interface, in bytes. When not set, the value configured on the switch is kept.",
			},
			"autoneg": &schema.Schema{
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.StringInSlice([]string{"on", "off"}, false),
				Description:  "Auto-negotiation state of the interface (on or off). When off, duplex and speeds are required. When not set, the value configured on the switch is kept.",
			},
			"duplex": &schema.Schema{
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.StringInSlice([]string{"full", "half"}, false),
				Description:  "Duplex mode of the interface (full or half). Must not be set when autoneg is on, and requires a single speed. Once configured, it cannot be removed by this resource.",
			},
			"speeds": &schema.Schema{
				Type:        schema.TypeSet,
				Optional:    true,
				Computed:    true,
				Elem:        &schema.Schema{Type: schema.TypeInt},
				Description: "Speeds of the interface in megabits per second. Only one speed can be set together with duplex. Supported values depend on the hardware of the interface. Once configured, it cannot be removed by this resource.",
			},
		},
	}

	for key, attribute := range interfaceOptionsSchema() {
		r.Schema[key] = attribute
	}

	return r
}

// interfaceSpeeds returns the configured speeds as a list of integers.
func interfaceSpeeds(d *schema.ResourceData) []int {
	var speeds []int
	for _, speed := range d.Get("speeds").(*schema.Set).List() {
		speeds = append(speeds, speed.(int))
	}
	sort.Ints(speeds)
	return speeds
}

func resourceInterfaceCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	// Warning or errors can be collected in a slice type
	var diags diag.Diagnostics
	var err error

	sw := m.(*aoscxgo.Client)

	tmp_int := aoscxgo.Interface{
		Name:        d.Get("name").(string),
		Description: d.Get("description").(string),
		AdminState:  d.Get("admin_state").(string),
		Mtu:         d.Get("mtu").(int),
		Autoneg:     d.Get("autoneg").(string),
		Duplex:      d.Get("duplex").(string),
		Speeds:      interfaceSpeeds(d),
	}
	applyInterfaceOptions(d, &tmp_int)

	err = tmp_int.Create(sw)

	//defer logout(tr, cookie, url)

	if materialized := tmp_int.GetStatus(); !materialized {

		desired := tmp_int

		err = tmp_int.Get(sw)

		if err != nil {
			{
				diags = append(diags, diag.Errorf("Error in Creating Interface: %s", err)...)
				return diags
			}
		}

		// Get overwrites the fields with the values read from the switch;
		// restore the configured ones so the Update below applies them.
		tmp_int.Description = desired.Description
		tmp_int.AdminState = desired.AdminState
		tmp_int.Mtu = desired.Mtu
		tmp_int.Autoneg = desired.Autoneg
		tmp_int.Duplex = desired.Duplex
		tmp_int.Speeds = desired.Speeds
		applyInterfaceOptions(d, &tmp_int)

		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "Interface Already Existing",
			Detail:   string(tmp_int.Name),
		})

		err = tmp_int.Update(sw)

		if err != nil {
			if err.(*aoscxgo.RequestError).StatusCode == "404 Not Found" {
				diags = append(diags, diag.Errorf("Error Updating Interface does not exist: %s", err.(*aoscxgo.RequestError).StatusCode)...)
				return diags
			} else if err.(*aoscxgo.RequestError).StatusCode != "204 No Content" {
				diags = append(diags, diag.Errorf("Error in Updating Interface: %s", err.(*aoscxgo.RequestError).StatusCode)...)
				return diags
			}
		}

	}

	d.SetId(d.Get("name").(string))
	d.Set("name", d.Get("name").(string))

	resourceInterfaceRead(ctx, d, m)

	return diags
}

func resourceInterfaceRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	// Warning or errors can be collected in a slice type
	var diags diag.Diagnostics
	var err error

	sw := m.(*aoscxgo.Client)

	// Retrieve Interface from sw if existing
	tmp_int := aoscxgo.Interface{
		Name: d.Get("name").(string),
	}
	//tmp_vlan.GetStatus() will return if existing
	err = tmp_int.Get(sw)

	if err != nil {
		//Failure in VLAN retrieval
		d.SetId("")
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "Interface Not Found",
			Detail:   "Interface Not Found",
		})
		return diags
	}

	d.Set("name", tmp_int.Name)
	d.Set("description", tmp_int.Description)
	d.Set("admin_state", tmp_int.AdminState)
	d.Set("mtu", tmp_int.Mtu)
	d.Set("autoneg", tmp_int.Autoneg)
	d.Set("duplex", tmp_int.Duplex)
	d.Set("speeds", tmp_int.Speeds)
	setInterfaceOptions(d, &tmp_int)

	return diags
}

func resourceInterfaceUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	// Warning or errors can be collected in a slice type
	var diags diag.Diagnostics
	var err error

	sw := m.(*aoscxgo.Client)

	// Retrieve Interface from sw if existing
	tmp_int := aoscxgo.Interface{
		Name: d.Get("name").(string),
	}
	//tmp_vlan.GetStatus() will return if existing
	err = tmp_int.Get(sw)

	if d.HasChange("description") {
		tmp_int.Description = d.Get("description").(string)
	}

	if d.HasChange("admin_state") {
		tmp_state := d.Get("admin_state").(string)
		if tmp_state == "" || (tmp_state != "down" && tmp_state != "up") {
			tmp_int.AdminState = "down"
			d.Set("admin_state", "down")
			// Should enforce value can only be up or down
		}
		tmp_int.AdminState = tmp_state
	}

	if d.HasChange("mtu") {
		tmp_int.Mtu = d.Get("mtu").(int)
	}

	if d.HasChange("autoneg") {
		tmp_int.Autoneg = d.Get("autoneg").(string)
	}

	if d.HasChange("duplex") {
		tmp_int.Duplex = d.Get("duplex").(string)
	}

	if d.HasChange("speeds") {
		tmp_int.Speeds = interfaceSpeeds(d)
	}

	applyInterfaceOptions(d, &tmp_int)

	// The switch keeps a previous duplex when autoneg is turned on, but
	// duplex is not accepted together with autoneg on.
	if tmp_int.Autoneg == "on" {
		tmp_int.Duplex = ""
	}

	err = tmp_int.Update(sw)

	if err != nil {
		if err.(*aoscxgo.RequestError).StatusCode == "404 Not Found" {
			diags = append(diags, diag.Errorf("Error Updating Interface does not exist: %s", err.(*aoscxgo.RequestError).StatusCode)...)
			return diags
		} else if err.(*aoscxgo.RequestError).StatusCode != "204 No Content" {
			diags = append(diags, diag.Errorf("Error in Updating Interface: %s", err.(*aoscxgo.RequestError).StatusCode)...)
			return diags
		}
	}

	return resourceInterfaceRead(ctx, d, m)
}

func resourceInterfaceDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	// Warning or errors can be collected in a slice type
	var diags diag.Diagnostics
	var err error

	sw := m.(*aoscxgo.Client)

	// Create Interface Obj
	tmp_int := aoscxgo.Interface{
		Name: d.Get("name").(string),
	}

	err = tmp_int.Delete(sw)

	if err != nil {
		if err.(*aoscxgo.RequestError).StatusCode == "404 Not Found" {
			diags = append(diags, diag.Errorf("Error Updating Interface does not exist: %s", err.(*aoscxgo.RequestError).StatusCode)...)
			return diags
		} else if err.(*aoscxgo.RequestError).StatusCode != "204 No Content" {
			diags = append(diags, diag.Errorf("Error in Updating Interface: %s ", err.(*aoscxgo.RequestError).StatusCode)...)
			return diags
		}
	}

	d.SetId("")
	return nil
}
