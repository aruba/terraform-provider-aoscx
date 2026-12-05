package aoscx

import (
	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

var vsxSchemaAttributes = func() []roleAttribute {
	role := roleString("device_role", "Role of the switch in the VSX pair: primary or secondary.", "primary", "secondary")
	role.schema.Optional = false
	role.schema.Required = true
	attributes := serverDefaults([]roleAttribute{
		roleString("system_mac", "System MAC address used by the L2 control plane protocols, in xx:xx:xx:xx:xx:xx format. Both switches of the pair must have the same one."),
		roleString("isl_port", "Interface used as inter-switch link, a physical port or a LAG. It must be configured as a trunk allowing all the VLANs."),
		roleMap("isl_timers", "Timers of the ISL in seconds: timeout, peer_detect_interval, hold_time and hello_interval."),
		roleString("keepalive_vrf", "VRF used by the keepalive. The keepalive is disabled when it is not set."),
		roleString("keepalive_src_ip", "IPv4 address of this switch for the keepalive, without mask. It must be set with keepalive_peer_ip."),
		roleString("keepalive_peer_ip", "IPv4 address of the peer for the keepalive, without mask. It must be set with keepalive_src_ip."),
		roleInt("keepalive_udp_port", "UDP port of the keepalive."),
		roleMap("keepalive_timers", "Timers of the keepalive in seconds: hello_interval and dead_interval."),
		roleInt("linkup_delay_timer", "Seconds the multi-chassis LAGs are held down after the ISL is established and the switches are synchronized."),
		roleBool("config_sync_disable", "Disable the VSX configuration synchronization."),
		roleSet("config_sync_features", "Features whose configuration is synchronized between the peers, for example aaa, bgp, dns or vrrp.", schema.TypeString),
		roleBool("split_recovery_disable", "Disable the split brain recovery."),
		roleString("software_update_url", "URL to download the software from, TFTP and USB are supported."),
		roleString("software_update_vrf", "VRF used to download the software. The default VRF is used when it is not set."),
		roleInt("software_update_schedule_time", "Time of the software update, in seconds since epoch."),
		roleInt("software_update_abort_request", "Number of times the abort of a software update was requested."),
	})
	for _, a := range attributes {
		if a.key == "keepalive_src_ip" || a.key == "keepalive_peer_ip" {
			a.schema.ValidateFunc = validation.IsIPv4Address
		}
	}
	return append([]roleAttribute{role}, attributes...)
}()

func vsxFromData(d *schema.ResourceData, settings map[string]interface{}) aoscxgo.Vsx {
	return aoscxgo.Vsx{Role: d.Get("device_role").(string), Settings: settings}
}

func resourceVsx() *schema.Resource {
	return settingsResource{
		description: "Resource to configure VSX on AOS-CX switches. The switch must run a profile that supports VSX. " +
			"Only the attributes that are set are sent to the switch. Deleting the resource deletes the VSX configuration.",
		label:      "VSX",
		attributes: vsxSchemaAttributes,
		id:         func(d *schema.ResourceData) string { return "vsx" },
		create: func(sw *aoscxgo.Client, d *schema.ResourceData, settings map[string]interface{}) error {
			vsx := vsxFromData(d, settings)
			return vsx.Create(sw)
		},
		update: func(sw *aoscxgo.Client, d *schema.ResourceData, settings map[string]interface{}) error {
			vsx := vsxFromData(d, settings)
			return vsx.Update(sw)
		},
		read: func(sw *aoscxgo.Client, d *schema.ResourceData) (map[string]interface{}, error) {
			vsx := aoscxgo.Vsx{}
			err := vsx.Get(sw)
			return vsx.Settings, err
		},
		delete: func(sw *aoscxgo.Client, d *schema.ResourceData) error {
			vsx := aoscxgo.Vsx{}
			return vsx.Delete(sw)
		},
		importID: func(d *schema.ResourceData, id string) error { return nil },
	}.resource()
}
