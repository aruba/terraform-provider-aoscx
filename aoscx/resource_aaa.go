package aoscx

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

var passwordAuthMethods = []string{"pap", "chap"}

func forceNewString(description string, defaultValue string, choices ...string) *schema.Schema {
	s := &schema.Schema{Type: schema.TypeString, ForceNew: true, Description: description}
	if defaultValue != "" {
		s.Optional = true
		s.Default = defaultValue
	} else {
		s.Required = true
	}
	if len(choices) > 0 {
		s.ValidateFunc = validation.StringInSlice(choices, false)
	}
	return s
}

func noopUpdate(*aoscxgo.Client, *schema.ResourceData, map[string]interface{}) error {
	return nil
}

var radiusServerSchemaAttributes = serverDefaults([]roleAttribute{
	roleSecret("passkey", "Shared secret of the server."),
	roleString("auth_type", "Authentication type: pap or chap.", passwordAuthMethods...),
	roleInt("accounting_udp_port", "UDP port used for the accounting."),
	roleInt("retries", "Number of retries."),
	roleInt("timeout", "Timeout in seconds."),
	roleInt("tls_initial_connection_timeout", "TLS initial connection timeout in seconds."),
	roleBool("msg_authenticator_check", "Check the message authenticator of the responses."),
	roleBool("tracking_enable", "Enable the tracking of the server."),
	roleString("tracking_method", "Tracking method: status-server, keep-alive or access-request.", "status-server", "keep-alive", "access-request"),
	roleString("tracking_mode", "Tracking mode: any or dead-only.", "any", "dead-only"),
	roleString("port_access", "Port access tracking method: status-server or keep-alive.", "status-server", "keep-alive"),
	roleInt("default_group_priority", "Priority of the server in the groups it is added to by default. The switch requires a priority, 1 is used when it is not set."),
	roleMap("server_group", "Server groups the server belongs to, as a map of group name to priority in the group."),
})

func radiusServerFromData(d *schema.ResourceData, settings map[string]interface{}) aoscxgo.RadiusServer {
	return aoscxgo.RadiusServer{
		Vrf:      d.Get("vrf").(string),
		Address:  d.Get("address").(string),
		Port:     d.Get("port").(int),
		PortType: d.Get("port_type").(string),
		Settings: settings,
	}
}

func resourceRadiusServer() *schema.Resource {
	return settingsResource{
		description: "Resource to configure a RADIUS server on AOS-CX switches. " +
			"The passkey is write-only: it is sent to the switch but never read back, so a change made on the switch is not detected.",
		label: "RADIUS Server",
		identity: map[string]*schema.Schema{
			"vrf":       forceNewString("Name of the VRF used to reach the server.", "default"),
			"address":   forceNewString("IPv4, IPv6 address or FQDN of the server.", ""),
			"port":      {Type: schema.TypeInt, Optional: true, ForceNew: true, Default: 1812, Description: "Port of the server."},
			"port_type": forceNewString("Transport of the server: udp or tcp.", "udp", "udp", "tcp"),
		},
		attributes: radiusServerSchemaAttributes,
		id: func(d *schema.ResourceData) string {
			return fmt.Sprintf("%s/%s/%d/%s", d.Get("vrf"), d.Get("address"), d.Get("port"), d.Get("port_type"))
		},
		create: func(sw *aoscxgo.Client, d *schema.ResourceData, settings map[string]interface{}) error {
			server := radiusServerFromData(d, settings)
			return server.Create(sw)
		},
		update: func(sw *aoscxgo.Client, d *schema.ResourceData, settings map[string]interface{}) error {
			server := radiusServerFromData(d, settings)
			return server.Update(sw)
		},
		read: func(sw *aoscxgo.Client, d *schema.ResourceData) (map[string]interface{}, error) {
			server := radiusServerFromData(d, nil)
			err := server.Get(sw)
			return server.Settings, err
		},
		delete: func(sw *aoscxgo.Client, d *schema.ResourceData) error {
			server := radiusServerFromData(d, nil)
			return server.Delete(sw)
		},
		importID: func(d *schema.ResourceData, id string) error {
			parts := strings.Split(id, "/")
			if len(parts) != 4 {
				return fmt.Errorf("invalid import ID %q: expected vrf/address/port/port_type, for example default/10.0.0.1/1812/udp", id)
			}
			port, err := strconv.Atoi(parts[2])
			if err != nil {
				return fmt.Errorf("invalid import ID %q: the port must be a number", id)
			}
			d.Set("vrf", parts[0])
			d.Set("address", parts[1])
			d.Set("port", port)
			return d.Set("port_type", parts[3])
		},
	}.resource()
}

var tacacsServerSchemaAttributes = serverDefaults([]roleAttribute{
	roleSecret("passkey", "Shared secret of the server."),
	roleString("auth_type", "Authentication type: pap or chap.", passwordAuthMethods...),
	roleInt("timeout", "Timeout in seconds."),
	roleBool("tracking_enable", "Enable the tracking of the server."),
	roleInt("default_group_priority", "Priority of the server in the groups it is added to by default. The switch requires a priority, 1 is used when it is not set."),
	roleInt("user_group_priority", "Priority of the server in the user groups."),
	roleMap("server_group", "Server groups the server belongs to, as a map of group name to priority in the group."),
})

func tacacsServerFromData(d *schema.ResourceData, settings map[string]interface{}) aoscxgo.TacacsServer {
	return aoscxgo.TacacsServer{
		Vrf:      d.Get("vrf").(string),
		Address:  d.Get("address").(string),
		TcpPort:  d.Get("tcp_port").(int),
		Settings: settings,
	}
}

func resourceTacacsServer() *schema.Resource {
	return settingsResource{
		description: "Resource to configure a TACACS+ server on AOS-CX switches. " +
			"The passkey is write-only: it is sent to the switch but never read back, so a change made on the switch is not detected.",
		label: "TACACS Server",
		identity: map[string]*schema.Schema{
			"vrf":      forceNewString("Name of the VRF used to reach the server.", "default"),
			"address":  forceNewString("IPv4, IPv6 address or FQDN of the server.", ""),
			"tcp_port": {Type: schema.TypeInt, Optional: true, ForceNew: true, Default: 49, Description: "TCP port of the server."},
		},
		attributes: tacacsServerSchemaAttributes,
		id: func(d *schema.ResourceData) string {
			return fmt.Sprintf("%s/%s/%d", d.Get("vrf"), d.Get("address"), d.Get("tcp_port"))
		},
		create: func(sw *aoscxgo.Client, d *schema.ResourceData, settings map[string]interface{}) error {
			server := tacacsServerFromData(d, settings)
			return server.Create(sw)
		},
		update: func(sw *aoscxgo.Client, d *schema.ResourceData, settings map[string]interface{}) error {
			server := tacacsServerFromData(d, settings)
			return server.Update(sw)
		},
		read: func(sw *aoscxgo.Client, d *schema.ResourceData) (map[string]interface{}, error) {
			server := tacacsServerFromData(d, nil)
			err := server.Get(sw)
			return server.Settings, err
		},
		delete: func(sw *aoscxgo.Client, d *schema.ResourceData) error {
			server := tacacsServerFromData(d, nil)
			return server.Delete(sw)
		},
		importID: func(d *schema.ResourceData, id string) error {
			parts := strings.Split(id, "/")
			if len(parts) != 3 {
				return fmt.Errorf("invalid import ID %q: expected vrf/address/tcp_port, for example default/10.0.0.1/49", id)
			}
			port, err := strconv.Atoi(parts[2])
			if err != nil {
				return fmt.Errorf("invalid import ID %q: the port must be a number", id)
			}
			d.Set("vrf", parts[0])
			d.Set("address", parts[1])
			return d.Set("tcp_port", port)
		},
	}.resource()
}

func resourceAaaServerGroup() *schema.Resource {
	return settingsResource{
		description: "Resource to configure an AAA server group on AOS-CX switches. " +
			"The servers are added to the group with the server_group attribute of the RADIUS and TACACS+ server resources.",
		label: "AAA Server Group",
		identity: map[string]*schema.Schema{
			"name": forceNewString("Name of the group.", ""),
			"type": forceNewString("Type of the group: radius or tacacs.", "", "radius", "tacacs"),
		},
		id:     func(d *schema.ResourceData) string { return d.Get("name").(string) },
		update: noopUpdate,
		create: func(sw *aoscxgo.Client, d *schema.ResourceData, settings map[string]interface{}) error {
			group := aoscxgo.AaaServerGroup{Name: d.Get("name").(string), Type: d.Get("type").(string)}
			return group.Create(sw)
		},
		read: func(sw *aoscxgo.Client, d *schema.ResourceData) (map[string]interface{}, error) {
			group := aoscxgo.AaaServerGroup{Name: d.Get("name").(string)}
			if err := group.Get(sw); err != nil {
				return nil, err
			}
			d.Set("type", group.Type)
			return nil, nil
		},
		delete: func(sw *aoscxgo.Client, d *schema.ResourceData) error {
			group := aoscxgo.AaaServerGroup{Name: d.Get("name").(string)}
			return group.Delete(sw)
		},
		importID: func(d *schema.ResourceData, id string) error { return d.Set("name", id) },
	}.resource()
}

var aaaServerGroupPrioSchemaAttributes = []roleAttribute{
	roleList("authentication_group_prios", "Names of the server groups used for the authentication, in order."),
	roleList("authorization_group_prios", "Names of the server groups used for the authorization, in order."),
	roleList("accounting_group_prios", "Names of the server groups used for the accounting, in order."),
	roleList("radius_authorize_only_group_prios", "Names of the RADIUS server groups used for the authorization only, in order."),
}

func resourceAaaServerGroupPrio() *schema.Resource {
	return settingsResource{
		description: "Resource to configure the AAA server groups used by a session type on AOS-CX switches. " +
			"The configuration of a session type always exists: deleting the resource removes all the groups from it.",
		label: "AAA Server Group Priority",
		identity: map[string]*schema.Schema{
			"session_type": forceNewString("Session type: console, default, gnmi, https-server, mcp, ssh or telnet.", "", "console", "default", "gnmi", "https-server", "mcp", "ssh", "telnet"),
		},
		attributes: aaaServerGroupPrioSchemaAttributes,
		id:         func(d *schema.ResourceData) string { return d.Get("session_type").(string) },
		update: func(sw *aoscxgo.Client, d *schema.ResourceData, settings map[string]interface{}) error {
			prio := aoscxgo.AaaServerGroupPrio{SessionType: d.Get("session_type").(string), Settings: settings}
			return prio.Update(sw)
		},
		read: func(sw *aoscxgo.Client, d *schema.ResourceData) (map[string]interface{}, error) {
			prio := aoscxgo.AaaServerGroupPrio{SessionType: d.Get("session_type").(string)}
			err := prio.Get(sw)
			return prio.Settings, err
		},
		delete: func(sw *aoscxgo.Client, d *schema.ResourceData) error {
			settings := map[string]interface{}{}
			for _, a := range aaaServerGroupPrioSchemaAttributes {
				settings[a.key] = []string{}
			}
			prio := aoscxgo.AaaServerGroupPrio{SessionType: d.Get("session_type").(string), Settings: settings}
			return prio.Update(sw)
		},
		importID: func(d *schema.ResourceData, id string) error { return d.Set("session_type", id) },
	}.resource()
}

var aaaSchemaAttributes = serverDefaults([]roleAttribute{
	roleBool("fail_through", "Try the next authentication server group when the current one rejects the user."),
	roleBool("authorization_fail_through", "Try the next authorization server group when the current one fails."),
	roleBool("accounting_fail_through", "Try the next accounting server group when the current one fails."),
	roleInt("console_lockout_time", "Lockout time of the console users in seconds."),
	roleInt("login_lockout_time", "Lockout time of the login users in seconds."),
	roleBool("privilege_elevation", "Enable the privilege elevation."),
	roleBool("dot1x_auth_enable", "Enable the 802.1X authentication globally."),
	roleString("dot1x_remote_auth_method", "Remote authentication method of 802.1X: eap-radius.", "eap-radius"),
	roleString("dot1x_radius_server_group", "RADIUS server group used for 802.1X."),
	roleBool("mac_auth_enable", "Enable the MAC authentication globally."),
	roleString("mac_auth_address_format", "Format of the MAC address used as user name by the MAC authentication.", "no-delimiter", "single-dash", "multi-dash", "multi-colon", "no-delimiter-uppercase", "single-dash-uppercase", "multi-dash-uppercase", "multi-colon-uppercase"),
	roleString("mac_auth_radius_auth_method", "RADIUS authentication method of the MAC authentication: chap or pap.", "chap", "pap"),
	roleString("mac_auth_radius_server_group", "RADIUS server group used for the MAC authentication."),
	roleSecret("mac_auth_password", "Password used by the MAC authentication."),
	roleString("portaccess_accounting_radius_server_group", "RADIUS server group used for the port access accounting."),
	roleBool("portaccess_local_accounting_enable", "Enable the local port access accounting."),
	roleString("radius_auth", "RADIUS authentication method: pap or chap.", passwordAuthMethods...),
	roleInt("radius_retries", "Default number of retries of the RADIUS servers."),
	roleInt("radius_timeout", "Default timeout of the RADIUS servers in seconds."),
	roleInt("radius_dns_query_interval", "RADIUS DNS query interval in seconds."),
	roleInt("radius_dns_refresh_interval", "RADIUS DNS refresh interval in seconds."),
	roleInt("radius_keep_alive_idle_time", "RADIUS keep-alive idle time in seconds."),
	roleBool("radius_service_type_in_access_req", "Send the service type in the Access-Request messages."),
	roleInt("radius_tracking_time_interval", "RADIUS tracking interval in seconds."),
	roleString("radius_tracking_user_name", "User name used by the RADIUS tracking."),
	roleInt("radius_tls_timeout", "RADIUS TLS timeout in seconds."),
	roleInt("radius_tls_initial_connection_timeout", "RADIUS TLS initial connection timeout in seconds."),
	roleInt("status_server_message_interval", "Interval of the Status-Server messages in seconds."),
	roleString("tacacs_auth", "TACACS+ authentication method: pap or chap.", passwordAuthMethods...),
	roleInt("tacacs_timeout", "Default timeout of the TACACS+ servers in seconds."),
	roleBool("tacacs_single_connection_disable", "Disable the single connection to the TACACS+ servers."),
	roleInt("tacacs_tracking_time_interval", "TACACS+ tracking interval in seconds."),
	roleString("tacacs_tracking_user_name", "User name used by the TACACS+ tracking."),
})

func resourceAaa() *schema.Resource {
	return settingsResource{
		description: "Resource to configure the global AAA settings of AOS-CX switches. " +
			"The settings always exist on the switch: only the attributes that are set are sent, " +
			"and deleting the resource leaves the switch configuration unchanged.",
		label:      "AAA",
		attributes: aaaSchemaAttributes,
		id:         func(d *schema.ResourceData) string { return "aaa" },
		update: func(sw *aoscxgo.Client, d *schema.ResourceData, settings map[string]interface{}) error {
			aaa := aoscxgo.Aaa{Settings: settings}
			return aaa.Update(sw)
		},
		read: func(sw *aoscxgo.Client, d *schema.ResourceData) (map[string]interface{}, error) {
			aaa := aoscxgo.Aaa{}
			err := aaa.Get(sw)
			return aaa.Settings, err
		},
		importID: func(d *schema.ResourceData, id string) error { return nil },
	}.resource()
}

var aaaAccountingSchemaAttributes = serverDefaults([]roleAttribute{
	roleString("accounting_mode", "Accounting mode: start-stop or stop-only.", "start-stop", "stop-only"),
	roleBool("interim_update_enable", "Send interim updates."),
	roleInt("interim_update_interval", "Interval of the interim updates in minutes."),
	roleBool("interim_update_onreauth_enable", "Send an interim update on reauthentication."),
})

func resourceAaaAccounting() *schema.Resource {
	return settingsResource{
		description: "Resource to configure the AAA accounting attributes of a session type on AOS-CX switches.",
		label:       "AAA Accounting",
		identity: map[string]*schema.Schema{
			"session_type": forceNewString("Session type: port-access.", "port-access", "port-access"),
		},
		attributes: aaaAccountingSchemaAttributes,
		id:         func(d *schema.ResourceData) string { return d.Get("session_type").(string) },
		create: func(sw *aoscxgo.Client, d *schema.ResourceData, settings map[string]interface{}) error {
			accounting := aoscxgo.AaaAccounting{SessionType: d.Get("session_type").(string), Settings: settings}
			return accounting.Create(sw)
		},
		update: func(sw *aoscxgo.Client, d *schema.ResourceData, settings map[string]interface{}) error {
			accounting := aoscxgo.AaaAccounting{SessionType: d.Get("session_type").(string), Settings: settings}
			return accounting.Update(sw)
		},
		read: func(sw *aoscxgo.Client, d *schema.ResourceData) (map[string]interface{}, error) {
			accounting := aoscxgo.AaaAccounting{SessionType: d.Get("session_type").(string)}
			err := accounting.Get(sw)
			return accounting.Settings, err
		},
		delete: func(sw *aoscxgo.Client, d *schema.ResourceData) error {
			accounting := aoscxgo.AaaAccounting{SessionType: d.Get("session_type").(string)}
			return accounting.Delete(sw)
		},
		importID: func(d *schema.ResourceData, id string) error { return d.Set("session_type", id) },
	}.resource()
}
