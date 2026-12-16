package aoscx

import (
	"fmt"
	"strings"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

var portAccessSchemaAttributes = serverDefaults([]roleAttribute{
	roleBool("port_security_enable", "Enable the port security globally."),
	roleBool("port_security_trap_disable", "Disable the port security traps."),
	roleBool("port_access_client_move_secure_enable", "Enable the secure client move."),
	roleBool("port_access_client_moves_disable", "Disable the client moves."),
	roleBool("port_access_event_log_client_enable", "Enable the event logs of the clients."),
	roleBool("port_access_gbp_reflexive_enable", "Enable the reflexive group based policies."),
	roleBool("port_access_policy_reflexive_enable", "Enable the reflexive policies."),
})

func resourcePortAccess() *schema.Resource {
	return settingsResource{
		description: "Resource to configure the global port access settings of AOS-CX switches. " +
			"The settings always exist on the switch: only the attributes that are set are sent, " +
			"and deleting the resource leaves the switch configuration unchanged.",
		label:      "Port Access",
		attributes: portAccessSchemaAttributes,
		id:         func(d *schema.ResourceData) string { return "port_access" },
		update: func(sw *aoscxgo.Client, d *schema.ResourceData, settings map[string]interface{}) error {
			portAccess := aoscxgo.PortAccess{Settings: settings}
			return portAccess.Update(sw)
		},
		read: func(sw *aoscxgo.Client, d *schema.ResourceData) (map[string]interface{}, error) {
			portAccess := aoscxgo.PortAccess{}
			err := portAccess.Get(sw)
			return portAccess.Settings, err
		},
		importID: func(d *schema.ResourceData, id string) error { return nil },
	}.resource()
}

var portAccessInterfaceSchemaAttributes = serverDefaults([]roleAttribute{
	roleBool("port_access_concurrent_onboarding", "Enable the concurrent onboarding."),
	roleInt("port_access_clients_limit", "Maximum number of clients on the interface."),
	roleString("port_access_auth_mode", "Authentication mode: client-mode or device-mode.", "client-mode", "device-mode"),
	roleList("port_access_allow_bpdu", "Types of BPDU that are allowed on the interface."),
	roleBool("aaa_port_access_radius_override_enable", "Allow the RADIUS server to override the port access configuration."),
	roleBool("port_access_disable_lldp_auth", "Disable the LLDP authentication."),
	roleString("port_access_lldp_authentication_mac", "MAC address used by the LLDP authentication: chassis-mac or port-mac.", "chassis-mac", "port-mac"),
	roleList("aaa_auth_precedence", "Authentication methods of the interface in order of precedence: dot1x and mac-auth."),
})

func resourcePortAccessInterface() *schema.Resource {
	return settingsResource{
		description: "Resource to configure the port access settings of an interface on AOS-CX switches. " +
			"Only the attributes that are set are sent, and deleting the resource leaves the interface configuration unchanged.",
		label: "Port Access Interface",
		identity: map[string]*schema.Schema{
			"interface": forceNewString("Name of the interface, for example 1/1/1.", ""),
		},
		attributes: portAccessInterfaceSchemaAttributes,
		id:         func(d *schema.ResourceData) string { return d.Get("interface").(string) },
		update: func(sw *aoscxgo.Client, d *schema.ResourceData, settings map[string]interface{}) error {
			portAccess := aoscxgo.PortAccessInterface{Interface: d.Get("interface").(string), Settings: settings}
			return portAccess.Update(sw)
		},
		read: func(sw *aoscxgo.Client, d *schema.ResourceData) (map[string]interface{}, error) {
			portAccess := aoscxgo.PortAccessInterface{Interface: d.Get("interface").(string)}
			err := portAccess.Get(sw)
			return portAccess.Settings, err
		},
		importID: func(d *schema.ResourceData, id string) error { return d.Set("interface", id) },
	}.resource()
}

var portAccessAuthSchemaAttributes = serverDefaults([]roleAttribute{
	roleBool("auth_enable", "Enable the authentication method on the interface."),
	roleBool("reauth_enable", "Enable the periodic reauthentication."),
	roleInt("reauth_period", "Reauthentication period in seconds."),
	roleBool("cached_reauth_enable", "Enable the cached reauthentication."),
	roleInt("cached_reauth_period", "Cached reauthentication period in seconds."),
	roleInt("eapol_timeout", "EAPOL timeout in seconds."),
	roleInt("max_retries", "Maximum number of authentication retries."),
	roleInt("max_requests", "Maximum number of EAPOL requests."),
	roleInt("quiet_period", "Quiet period in seconds."),
	roleInt("discovery_period", "Discovery period in seconds."),
})

func portAccessAuthFromData(d *schema.ResourceData, settings map[string]interface{}) aoscxgo.PortAccessAuth {
	return aoscxgo.PortAccessAuth{
		Interface: d.Get("interface").(string),
		Method:    d.Get("authentication_method").(string),
		Settings:  settings,
	}
}

func resourcePortAccessAuth() *schema.Resource {
	return settingsResource{
		description: "Resource to configure the port access authentication of an interface, for 802.1X or MAC authentication, on AOS-CX switches.",
		label:       "Port Access Authentication",
		identity: map[string]*schema.Schema{
			"interface":             forceNewString("Name of the interface, for example 1/1/1.", ""),
			"authentication_method": forceNewString("Authentication method: dot1x or mac-auth.", "", "dot1x", "mac-auth"),
		},
		attributes: portAccessAuthSchemaAttributes,
		id: func(d *schema.ResourceData) string {
			return d.Get("interface").(string) + "/" + d.Get("authentication_method").(string)
		},
		create: func(sw *aoscxgo.Client, d *schema.ResourceData, settings map[string]interface{}) error {
			auth := portAccessAuthFromData(d, settings)
			return auth.Create(sw)
		},
		update: func(sw *aoscxgo.Client, d *schema.ResourceData, settings map[string]interface{}) error {
			auth := portAccessAuthFromData(d, settings)
			return auth.Update(sw)
		},
		read: func(sw *aoscxgo.Client, d *schema.ResourceData) (map[string]interface{}, error) {
			auth := portAccessAuthFromData(d, nil)
			err := auth.Get(sw)
			return auth.Settings, err
		},
		delete: func(sw *aoscxgo.Client, d *schema.ResourceData) error {
			auth := portAccessAuthFromData(d, nil)
			return auth.Delete(sw)
		},
		importID: func(d *schema.ResourceData, id string) error {
			index := strings.LastIndex(id, "/")
			if index < 1 {
				return fmt.Errorf("invalid import ID %q: expected interface/method, for example 1/1/1/dot1x", id)
			}
			d.Set("interface", id[:index])
			return d.Set("authentication_method", id[index+1:])
		},
	}.resource()
}
