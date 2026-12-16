package aoscx

import (
	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

// interfaceOptionsSchema returns the optional port attributes of
// aoscx_interface. They are optional and computed so that a value which is
// not configured keeps the configuration present on the switch.
func interfaceOptionsSchema() map[string]*schema.Schema {
	return map[string]*schema.Schema{
		"eee": &schema.Schema{
			Type:        schema.TypeBool,
			Optional:    true,
			Computed:    true,
			Description: "Enable Energy Efficient Ethernet on the interface.",
		},
		"error_control": &schema.Schema{
			Type:         schema.TypeString,
			Optional:     true,
			Computed:     true,
			ValidateFunc: validation.StringInSlice([]string{"auto", "none", "base-r-fec", "rs-fec"}, false),
			Description:  "Forward error correction (FEC) mode of the interface (auto, none, base-r-fec or rs-fec).",
		},
		"speed_downshift": &schema.Schema{
			Type:        schema.TypeBool,
			Optional:    true,
			Computed:    true,
			Description: "Enable speed downshift on the interface.",
		},
		"udld_enable": &schema.Schema{
			Type:        schema.TypeBool,
			Optional:    true,
			Computed:    true,
			Description: "Enable UDLD on the interface.",
		},
		"udld_interval": &schema.Schema{
			Type:         schema.TypeInt,
			Optional:     true,
			Computed:     true,
			ValidateFunc: validation.IntAtLeast(1),
			Description:  "UDLD probe interval, in milliseconds.",
		},
		"udld_retries": &schema.Schema{
			Type:         schema.TypeInt,
			Optional:     true,
			Computed:     true,
			ValidateFunc: validation.IntAtLeast(1),
			Description:  "Number of UDLD retries before the port is marked down.",
		},
		"loop_protect_enable": &schema.Schema{
			Type:        schema.TypeBool,
			Optional:    true,
			Computed:    true,
			Description: "Enable loop protection on the interface.",
		},
		"loop_protect_action": &schema.Schema{
			Type:         schema.TypeString,
			Optional:     true,
			Computed:     true,
			ValidateFunc: validation.StringInSlice([]string{"do-not-disable", "tx-disable", "tx-rx-disable"}, false),
			Description:  "Action taken when a loop is detected (do-not-disable, tx-disable or tx-rx-disable).",
		},
		"urpf_check": &schema.Schema{
			Type:         schema.TypeString,
			Optional:     true,
			Computed:     true,
			ValidateFunc: validation.StringInSlice([]string{"disable", "loose", "strict"}, false),
			Description:  "Unicast Reverse Path Forwarding mode of the interface (disable, loose or strict).",
		},
		"ip_mtu": &schema.Schema{
			Type:         schema.TypeInt,
			Optional:     true,
			Computed:     true,
			ValidateFunc: validation.IntAtLeast(1),
			Description:  "IP MTU of the interface, in bytes.",
		},
		"sflow_enabled": &schema.Schema{
			Type:        schema.TypeBool,
			Optional:    true,
			Computed:    true,
			Description: "Enable sFlow sampling on the interface. Set to false to disable it on the port, overriding the global sFlow setting.",
		},
	}
}

// isConfigured tells whether an attribute is set in the configuration. When
// the raw configuration is not available, it falls back to the non-zero check.
func isConfigured(d *schema.ResourceData, key string) bool {
	raw := d.GetRawConfig()
	if raw.IsNull() || !raw.IsKnown() || !raw.Type().IsObjectType() {
		_, ok := d.GetOk(key)
		return ok
	}
	return !raw.GetAttr(key).IsNull()
}

// configuredBool returns the value of a boolean attribute only when it is set
// in the configuration, so that false can be told apart from not set.
func configuredBool(d *schema.ResourceData, key string) *bool {
	if !isConfigured(d, key) {
		return nil
	}
	value := d.Get(key).(bool)
	return &value
}

// applyInterfaceOptions copies the optional attributes set in the
// configuration to the interface.
func applyInterfaceOptions(d *schema.ResourceData, i *aoscxgo.Interface) {
	i.Eee = configuredBool(d, "eee")
	i.SpeedDownshift = configuredBool(d, "speed_downshift")
	i.UdldEnable = configuredBool(d, "udld_enable")
	i.LoopProtectEnable = configuredBool(d, "loop_protect_enable")
	i.SflowEnabled = configuredBool(d, "sflow_enabled")

	if isConfigured(d, "error_control") {
		i.ErrorControl = d.Get("error_control").(string)
	}
	if isConfigured(d, "loop_protect_action") {
		i.LoopProtectAction = d.Get("loop_protect_action").(string)
	}
	if isConfigured(d, "urpf_check") {
		i.UrpfCheck = d.Get("urpf_check").(string)
	}
	if isConfigured(d, "udld_interval") {
		i.UdldInterval = d.Get("udld_interval").(int)
	}
	if isConfigured(d, "udld_retries") {
		i.UdldRetries = d.Get("udld_retries").(int)
	}
	if isConfigured(d, "ip_mtu") {
		i.IpMtu = d.Get("ip_mtu").(int)
	}
}

// setInterfaceOptions stores the optional attributes read from the switch.
func setInterfaceOptions(d *schema.ResourceData, i *aoscxgo.Interface) {
	setBool := func(key string, value *bool) {
		if value != nil {
			d.Set(key, *value)
		}
	}
	setBool("eee", i.Eee)
	setBool("speed_downshift", i.SpeedDownshift)
	setBool("udld_enable", i.UdldEnable)
	setBool("loop_protect_enable", i.LoopProtectEnable)
	setBool("sflow_enabled", i.SflowEnabled)
	d.Set("error_control", i.ErrorControl)
	d.Set("loop_protect_action", i.LoopProtectAction)
	d.Set("urpf_check", i.UrpfCheck)
	d.Set("udld_interval", i.UdldInterval)
	d.Set("udld_retries", i.UdldRetries)
	d.Set("ip_mtu", i.IpMtu)
}
