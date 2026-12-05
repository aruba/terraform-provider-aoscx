package aoscx

import (
	"context"
	"sort"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

type roleAttribute struct {
	key    string
	schema *schema.Schema
	// serverDefault is true when the switch gives the attribute a value when
	// it is not set, so that it is only sent when configured.
	serverDefault bool
}

func roleString(key, description string, choices ...string) roleAttribute {
	s := &schema.Schema{Type: schema.TypeString, Optional: true, Description: description}
	if len(choices) > 0 {
		s.ValidateFunc = validation.StringInSlice(choices, false)
	}
	return roleAttribute{key: key, schema: s}
}

func roleInt(key, description string) roleAttribute {
	return roleAttribute{key: key, schema: &schema.Schema{Type: schema.TypeInt, Optional: true, Description: description}}
}

func roleBool(key, description string) roleAttribute {
	return roleAttribute{key: key, schema: &schema.Schema{Type: schema.TypeBool, Optional: true, Computed: true, Description: description}, serverDefault: true}
}

func roleServerDefault(a roleAttribute) roleAttribute {
	a.schema.Computed = true
	a.serverDefault = true
	return a
}

func roleSet(key, description string, elem schema.ValueType) roleAttribute {
	return roleAttribute{key: key, schema: &schema.Schema{
		Type:        schema.TypeSet,
		Optional:    true,
		Elem:        &schema.Schema{Type: elem},
		Description: description,
	}}
}

var portAccessRoleSchemaAttributes = []roleAttribute{
	roleString("description", "Description of the role."),
	roleString("vlan_mode", "VLAN mode applied to the clients of the role: trunk, access, native-tagged or native-untagged.", "trunk", "access", "native-tagged", "native-untagged"),
	roleInt("vlan_tag", "Access or native VLAN ID assigned by the role."),
	roleString("vlan_name_tag", "Access or native VLAN name assigned by the role."),
	roleSet("vlan_trunks", "Tagged trunk VLAN IDs assigned by the role.", schema.TypeInt),
	roleSet("vlan_name_trunks", "Tagged trunk VLAN names assigned by the role.", schema.TypeString),
	roleInt("mtu", "MTU applied to the clients of the role."),
	roleString("auth_mode", "Authentication mode applied to the clients of the role: client-mode, device-mode, proxy-mode or multi-domain.", "client-mode", "device-mode", "proxy-mode", "multi-domain"),
	roleInt("reauth_period", "Reauthentication period in seconds."),
	roleInt("cached_reauth_period", "Cached reauthentication period in seconds."),
	roleServerDefault(roleString("client_inactivity_monitor", "Client inactivity monitoring mode: configured_timeout, dynamic_timeout or no_timeout.", "configured_timeout", "dynamic_timeout", "no_timeout")),
	roleServerDefault(roleInt("client_inactivity_timeout", "Client inactivity timeout in seconds.")),
	roleInt("max_session_time", "Maximum session time in seconds."),
	roleString("qos_trust_mode", "QoS trust mode applied to the clients of the role: none, cos or dscp.", "none", "cos", "dscp"),
	roleString("poe_priority", "PoE priority applied to the clients of the role: low, high or critical.", "low", "high", "critical"),
	roleString("poe_allocate_by_method", "Method used to allocate PoE power: class or usage.", "class", "usage"),
	roleString("pvlan_port_type", "Private VLAN port type: promiscuous or secondary.", "promiscuous", "secondary"),
	roleString("device_traffic_class", "Device traffic class assigned by the role: voice.", "voice"),
	roleBool("stp_admin_edge_port", "Configure the port as an STP admin edge port. Only sent to the switch when set."),
	roleBool("traffic_inspection_enable", "Enable the traffic inspection. Only sent to the switch when set."),
	roleBool("app_recognition_enable", "Enable the application recognition. Only sent to the switch when set."),
	roleString("in_policy", "Name of an existing port access policy to apply to the clients of the role."),
	roleString("in_abp", "Name of an existing port access application based policy to apply to the clients of the role."),
	roleString("in_gbp", "Name of an existing port access group based policy to apply to the clients of the role."),
	roleString("captive_portal_profile", "Name of an existing captive portal profile to associate with the role."),
	roleString("macsec_policy", "Name of an existing MACsec policy to associate with the role."),
}

func resourcePortAccessRole() *schema.Resource {
	attributes := map[string]*schema.Schema{
		"name": &schema.Schema{
			Type:        schema.TypeString,
			Required:    true,
			ForceNew:    true,
			Description: "Name of the role.",
		},
	}
	for _, a := range portAccessRoleSchemaAttributes {
		attributes[a.key] = a.schema
	}
	return &schema.Resource{
		Description: "Resource to configure port access roles (user roles) on AOS-CX switches. " +
			"The policies and profiles the role refers to must already exist.",
		CreateContext: resourcePortAccessRoleCreate,
		ReadContext:   resourcePortAccessRoleRead,
		UpdateContext: resourcePortAccessRoleUpdate,
		DeleteContext: resourcePortAccessRoleDelete,
		Importer:      importByName("name"),
		Schema:        attributes,
	}
}

// portAccessRoleFromData builds the role. The attributes that are not set are
// cleared on the switch, except the ones the switch gives a value, which are
// only sent when configured.
func portAccessRoleFromData(d *schema.ResourceData) aoscxgo.PortAccessRole {
	settings := map[string]interface{}{}
	for _, a := range portAccessRoleSchemaAttributes {
		if a.serverDefault && !isConfigured(d, a.key) {
			continue
		}
		switch a.schema.Type {
		case schema.TypeString:
			if value := d.Get(a.key).(string); value != "" {
				settings[a.key] = value
			} else {
				settings[a.key] = nil
			}
		case schema.TypeInt:
			if value := d.Get(a.key).(int); value != 0 {
				settings[a.key] = value
			} else {
				settings[a.key] = nil
			}
		case schema.TypeBool:
			settings[a.key] = d.Get(a.key).(bool)
		case schema.TypeSet:
			if a.schema.Elem.(*schema.Schema).Type == schema.TypeInt {
				numbers := []int{}
				for _, item := range d.Get(a.key).(*schema.Set).List() {
					numbers = append(numbers, item.(int))
				}
				sort.Ints(numbers)
				settings[a.key] = numbers
			} else {
				settings[a.key] = setToSortedStrings(d.Get(a.key).(*schema.Set))
			}
		}
	}
	return aoscxgo.PortAccessRole{Name: d.Get("name").(string), Settings: settings}
}

func resourcePortAccessRoleCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics
	sw := m.(*aoscxgo.Client)

	tmp := portAccessRoleFromData(d)
	desired := tmp
	name := desired.Name
	err := tmp.Create(sw)

	if !tmp.GetStatus() {
		existing := aoscxgo.PortAccessRole{Name: name}
		if get_err := existing.Get(sw); get_err != nil {
			return diag.Errorf("Error in Creating Port Access Role %s: %s", name, err)
		}
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "Port Access Role Already Existing",
			Detail:   name,
		})
		if err = desired.Update(sw); err != nil {
			return append(diags, diag.Errorf("Error in Updating Port Access Role %s: %s", name, err)...)
		}
	}

	d.SetId(name)
	return append(diags, resourcePortAccessRoleRead(ctx, d, m)...)
}

func resourcePortAccessRoleRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := aoscxgo.PortAccessRole{Name: d.Get("name").(string)}
	if err := tmp.Get(sw); err != nil {
		d.SetId("")
		return notFoundWarning("Port Access Role Not Found")
	}

	d.Set("name", tmp.Name)
	for _, a := range portAccessRoleSchemaAttributes {
		value, found := tmp.Settings[a.key]
		if !found {
			switch a.schema.Type {
			case schema.TypeString:
				value = ""
			case schema.TypeInt:
				value = 0
			case schema.TypeBool:
				if a.serverDefault {
					continue
				}
				value = false
			case schema.TypeSet:
				value = []interface{}{}
			}
		}
		switch typed := value.(type) {
		case []int:
			items := []interface{}{}
			for _, number := range typed {
				items = append(items, number)
			}
			value = items
		case []string:
			value = stringsToSet(typed)
		}
		d.Set(a.key, value)
	}
	return nil
}

func resourcePortAccessRoleUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := portAccessRoleFromData(d)
	if err := tmp.Update(sw); err != nil {
		return diag.Errorf("Error in Updating Port Access Role %s: %s", d.Id(), err)
	}
	return resourcePortAccessRoleRead(ctx, d, m)
}

func resourcePortAccessRoleDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := aoscxgo.PortAccessRole{Name: d.Get("name").(string)}
	if err := tmp.Delete(sw); err != nil {
		return diag.Errorf("Error in Deleting Port Access Role %s: %s", d.Id(), err)
	}
	d.SetId("")
	return nil
}
