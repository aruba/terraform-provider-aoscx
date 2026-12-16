package aoscx

import (
	"context"
	"fmt"
	"net"
	"strings"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func resourceSystem() *schema.Resource {
	return &schema.Resource{
		Description: "Resource to configure the global settings of AOS-CX switches. " +
			"There is a single system per switch, so it cannot be created: " +
			"destroying the resource removes the settings that it manages (the virtual MAC and the hostname when it is set) and keeps the switch otherwise unchanged.",
		CreateContext: resourceSystemCreate,
		ReadContext:   resourceSystemRead,
		UpdateContext: resourceSystemUpdate,
		DeleteContext: resourceSystemDelete,
		Importer: &schema.ResourceImporter{StateContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
			if d.Id() != "system" {
				return nil, fmt.Errorf("invalid import ID %q: expected system", d.Id())
			}
			return []*schema.ResourceData{d}, nil
		}},
		Schema: map[string]*schema.Schema{
			"virtual_mac": &schema.Schema{
				Type:     schema.TypeString,
				Optional: true,
				Description: "Global virtual MAC address (virtual-mac command), in the xx:xx:xx:xx:xx:xx format. " +
					"EVPN advertises it as the router MAC of the symmetric IRB routes. Removing it from the configuration removes it from the switch.",
				DiffSuppressFunc: func(k, old, new string, d *schema.ResourceData) bool {
					return strings.EqualFold(old, new)
				},
				ValidateFunc: func(i interface{}, k string) ([]string, []error) {
					value := i.(string)
					if hw, err := net.ParseMAC(value); err != nil || len(hw) != 6 || strings.ContainsAny(value, "-.") {
						return nil, []error{fmt.Errorf("%s must be a MAC address in the xx:xx:xx:xx:xx:xx format, got %q", k, value)}
					}
					return nil, nil
				},
			},
			"hostname": &schema.Schema{
				Type:     schema.TypeString,
				Optional: true,
				Description: "Host name of the switch (hostname command), checked by the switch (up to 32 characters, starting and ending with a letter or a digit). " +
					"It is managed only when it is set: removing it from the configuration removes it from the switch, " +
					"which then uses the host name received by DHCP or its default one.",
			},
		},
	}
}

func resourceSystemCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	mac := d.Get("virtual_mac").(string)
	tmp := aoscxgo.System{VirtualMac: &mac}
	if hostname, ok := d.GetOk("hostname"); ok {
		value := hostname.(string)
		tmp.Hostname = &value
	}
	if err := tmp.Update(sw); err != nil {
		return diag.Errorf("Error in Configuring the System: %s", err)
	}
	d.SetId("system")
	return resourceSystemRead(ctx, d, m)
}

func resourceSystemRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := aoscxgo.System{}
	if err := tmp.Get(sw); err != nil {
		d.SetId("")
		return notFoundWarning("System Not Found")
	}
	d.Set("virtual_mac", *tmp.VirtualMac)
	// An unmanaged hostname (DHCP or set by another tool) is left out of the state.
	if d.Get("hostname").(string) != "" {
		d.Set("hostname", *tmp.Hostname)
	}
	return nil
}

func resourceSystemUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	mac := d.Get("virtual_mac").(string)
	tmp := aoscxgo.System{VirtualMac: &mac}
	if d.HasChange("hostname") {
		hostname := d.Get("hostname").(string)
		tmp.Hostname = &hostname
	}
	if err := tmp.Update(sw); err != nil {
		return diag.Errorf("Error in Updating the System: %s", err)
	}
	return resourceSystemRead(ctx, d, m)
}

func resourceSystemDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	none := ""
	tmp := aoscxgo.System{VirtualMac: &none}
	if d.Get("hostname").(string) != "" {
		tmp.Hostname = &none
	}
	if err := tmp.Update(sw); err != nil {
		return diag.Errorf("Error in Deleting the System settings: %s", err)
	}
	d.SetId("")
	return nil
}
