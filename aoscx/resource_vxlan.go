package aoscx

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

var vxlanNameRegexp = regexp.MustCompile(`^vxlan[0-9]+$`)

func existingWarning(summary, detail string) diag.Diagnostic {
	return diag.Diagnostic{Severity: diag.Warning, Summary: summary, Detail: detail}
}

func notFoundWarning(summary string) diag.Diagnostics {
	return diag.Diagnostics{{Severity: diag.Warning, Summary: summary, Detail: summary}}
}

func resourceVxlanInterface() *schema.Resource {
	return &schema.Resource{
		Description: "Resource to configure a VXLAN interface (VTEP) on AOS-CX switches. " +
			"Most switches have a single VXLAN interface, vxlan1, which already exists: " +
			"creating it updates the existing interface. Deleting the resource deletes the interface.",
		CreateContext: resourceVxlanInterfaceCreate,
		ReadContext:   resourceVxlanInterfaceRead,
		UpdateContext: resourceVxlanInterfaceUpdate,
		DeleteContext: resourceVxlanInterfaceDelete,
		Importer:      importByName("name"),
		Schema: map[string]*schema.Schema{
			"name": &schema.Schema{
				Type:         schema.TypeString,
				Optional:     true,
				ForceNew:     true,
				Default:      "vxlan1",
				ValidateFunc: validation.StringMatch(vxlanNameRegexp, "must look like vxlan1"),
				Description:  "Name of the VXLAN interface.",
			},
			"source_ip": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "",
				Description: "IPv4 address of the local VTEP, usually the address of a loopback interface.",
			},
			"description": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "",
				Description: "Description of the interface.",
			},
			"dest_udp_port": &schema.Schema{
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      4789,
				ValidateFunc: validation.IntBetween(1, 65535),
				Description:  "Destination UDP port of the VXLAN packets.",
			},
			"enabled": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
				Description: "Administrative state of the interface.",
			},
			"inter_vxlan_bridging_mode": &schema.Schema{
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.StringInSlice([]string{"deny", "static-evpn", "static-all"}, false),
				Description:  "Bridging between VXLAN tunnels: deny, static-evpn (between static and EVPN tunnels) or static-all (between all tunnels). Only sent to the switch when set, because some platforms (6200) do not have it.",
			},
		},
	}
}

func vxlanInterfaceFromData(d *schema.ResourceData) aoscxgo.VxlanInterface {
	sourceIP := d.Get("source_ip").(string)
	description := d.Get("description").(string)
	port := d.Get("dest_udp_port").(int)
	enabled := d.Get("enabled").(bool)
	bridging := d.Get("inter_vxlan_bridging_mode").(string)
	var bridgingMode *string
	if bridging != "" {
		bridgingMode = &bridging
	}
	return aoscxgo.VxlanInterface{
		Name:               d.Get("name").(string),
		SourceIP:           &sourceIP,
		Description:        &description,
		DestUDPPort:        &port,
		Enabled:            &enabled,
		InterVxlanBridging: bridgingMode,
	}
}

func resourceVxlanInterfaceCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics
	sw := m.(*aoscxgo.Client)

	tmp := vxlanInterfaceFromData(d)
	desired := tmp
	err := tmp.Create(sw)

	if !tmp.GetStatus() {
		existing := aoscxgo.VxlanInterface{Name: desired.Name}
		if get_err := existing.Get(sw); get_err != nil {
			return diag.Errorf("Error in Creating VXLAN Interface %s: %s", desired.Name, err)
		}
		diags = append(diags, existingWarning("VXLAN Interface Already Existing", desired.Name))
		if err = desired.Update(sw); err != nil {
			return append(diags, diag.Errorf("Error in Updating VXLAN Interface %s: %s", desired.Name, err)...)
		}
	}

	d.SetId(desired.Name)
	return append(diags, resourceVxlanInterfaceRead(ctx, d, m)...)
}

func resourceVxlanInterfaceRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := aoscxgo.VxlanInterface{Name: d.Get("name").(string)}
	if err := tmp.Get(sw); err != nil {
		d.SetId("")
		return notFoundWarning("VXLAN Interface Not Found")
	}

	d.Set("source_ip", *tmp.SourceIP)
	d.Set("description", *tmp.Description)
	if tmp.DestUDPPort != nil {
		d.Set("dest_udp_port", *tmp.DestUDPPort)
	}
	d.Set("enabled", *tmp.Enabled)
	d.Set("inter_vxlan_bridging_mode", *tmp.InterVxlanBridging)
	return nil
}

func resourceVxlanInterfaceUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := vxlanInterfaceFromData(d)
	if err := tmp.Update(sw); err != nil {
		return diag.Errorf("Error in Updating VXLAN Interface %s: %s", d.Id(), err)
	}
	return resourceVxlanInterfaceRead(ctx, d, m)
}

func resourceVxlanInterfaceDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := aoscxgo.VxlanInterface{Name: d.Get("name").(string)}
	if err := tmp.Delete(sw); err != nil {
		return diag.Errorf("Error in Deleting VXLAN Interface %s: %s", d.Id(), err)
	}
	d.SetId("")
	return nil
}

func resourceVni() *schema.Resource {
	return &schema.Resource{
		Description: "Resource to configure a VXLAN network identifier (VNI) on AOS-CX switches. " +
			"A layer 2 VNI maps to a VLAN, a layer 3 VNI maps to a VRF.",
		CreateContext: resourceVniCreate,
		ReadContext:   resourceVniRead,
		UpdateContext: resourceVniUpdate,
		DeleteContext: resourceVniDelete,
		Importer:      &schema.ResourceImporter{StateContext: importVni},
		Schema: map[string]*schema.Schema{
			"vni_id": &schema.Schema{
				Type:         schema.TypeInt,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validation.IntBetween(1, 16777215),
				Description:  "VNI.",
			},
			"interface": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				ForceNew:    true,
				Default:     "vxlan1",
				Description: "Name of the VXLAN interface of the VNI.",
			},
			"vlan_id": &schema.Schema{
				Type:         schema.TypeInt,
				Optional:     true,
				ForceNew:     true,
				ExactlyOneOf: []string{"vlan_id", "vrf"},
				ValidateFunc: validation.IntBetween(1, 4094),
				Description:  "VLAN of a layer 2 VNI. The VLAN must already exist.",
			},
			"vrf": &schema.Schema{
				Type:         schema.TypeString,
				Optional:     true,
				ForceNew:     true,
				ExactlyOneOf: []string{"vlan_id", "vrf"},
				Description:  "VRF of a layer 3 VNI. The VRF must already exist.",
			},
			"routing": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Enable routing on the VNI. A layer 3 VNI is expected to have routing enabled. Only sent to the switch when set, because some platforms (6200) do not have it on layer 2 VNIs.",
			},
		},
	}
}

func vniFromData(d *schema.ResourceData) aoscxgo.Vni {
	routing := configuredBool(d, "routing")
	return aoscxgo.Vni{
		VniID:     d.Get("vni_id").(int),
		Interface: d.Get("interface").(string),
		Vlan:      d.Get("vlan_id").(int),
		Vrf:       d.Get("vrf").(string),
		Routing:   routing,
	}
}

// importVni imports a VNI identified by its ID, for example 10100.
func importVni(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	id, err := strconv.Atoi(d.Id())
	if err != nil || id < 1 || id > 16777215 {
		return nil, fmt.Errorf("invalid import ID %q: expected a VNI, for example 10100", d.Id())
	}
	if err := d.Set("vni_id", id); err != nil {
		return nil, err
	}
	return []*schema.ResourceData{d}, nil
}

func resourceVniCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics
	sw := m.(*aoscxgo.Client)

	tmp := vniFromData(d)
	desired := tmp
	id := strconv.Itoa(desired.VniID)
	err := tmp.Create(sw)

	if !tmp.GetStatus() {
		existing := aoscxgo.Vni{VniID: desired.VniID}
		if get_err := existing.Get(sw); get_err != nil {
			return diag.Errorf("Error in Creating VNI %s: %s", id, err)
		}
		diags = append(diags, existingWarning("VNI Already Existing", id))
		if err = desired.Update(sw); err != nil {
			return append(diags, diag.Errorf("Error in Updating VNI %s: %s", id, err)...)
		}
	}

	d.SetId(id)
	return append(diags, resourceVniRead(ctx, d, m)...)
}

func resourceVniRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := aoscxgo.Vni{VniID: d.Get("vni_id").(int)}
	if err := tmp.Get(sw); err != nil {
		d.SetId("")
		return notFoundWarning("VNI Not Found")
	}

	d.Set("interface", tmp.Interface)
	if tmp.Vlan != 0 {
		d.Set("vlan_id", tmp.Vlan)
	} else {
		d.Set("vrf", tmp.Vrf)
	}
	if tmp.Routing != nil {
		d.Set("routing", *tmp.Routing)
	}
	return nil
}

func resourceVniUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := vniFromData(d)
	if err := tmp.Update(sw); err != nil {
		return diag.Errorf("Error in Updating VNI %s: %s", d.Id(), err)
	}
	return resourceVniRead(ctx, d, m)
}

func resourceVniDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := aoscxgo.Vni{VniID: d.Get("vni_id").(int)}
	if err := tmp.Delete(sw); err != nil {
		return diag.Errorf("Error in Deleting VNI %s: %s", d.Id(), err)
	}
	d.SetId("")
	return nil
}

func resourceVtepPeer() *schema.Resource {
	return &schema.Resource{
		Description: "Resource to configure a static VXLAN tunnel endpoint (VTEP peer) on AOS-CX switches, " +
			"used for head-end replication of the flooded traffic of some VNIs. " +
			"The VNIs must already exist.",
		CreateContext: resourceVtepPeerCreate,
		ReadContext:   resourceVtepPeerRead,
		UpdateContext: resourceVtepPeerUpdate,
		DeleteContext: resourceVtepPeerDelete,
		Importer:      &schema.ResourceImporter{StateContext: importVtepPeer},
		Schema: map[string]*schema.Schema{
			"interface": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				ForceNew:    true,
				Default:     "vxlan1",
				Description: "Name of the VXLAN interface.",
			},
			"vrf": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				ForceNew:    true,
				Default:     "default",
				Description: "Name of the underlay VRF used to reach the peer.",
			},
			"destination": &schema.Schema{
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "IP address of the remote VTEP.",
			},
			"vni_ids": &schema.Schema{
				Type:        schema.TypeSet,
				Required:    true,
				MinItems:    1,
				Elem:        &schema.Schema{Type: schema.TypeInt},
				Description: "VNIs flooded to the peer.",
			},
		},
	}
}

func vtepPeerID(interfaceName, vrf, destination string) string {
	return interfaceName + "/" + vrf + "/" + destination
}

func vtepPeerFromData(d *schema.ResourceData) aoscxgo.VtepPeer {
	ids := []int{}
	for _, id := range d.Get("vni_ids").(*schema.Set).List() {
		ids = append(ids, id.(int))
	}
	sort.Ints(ids)
	return aoscxgo.VtepPeer{
		Interface:   d.Get("interface").(string),
		Vrf:         d.Get("vrf").(string),
		Destination: d.Get("destination").(string),
		VniIDs:      ids,
	}
}

// importVtepPeer imports a VTEP peer identified by its interface, VRF and
// destination, for example vxlan1/default/192.0.2.1.
func importVtepPeer(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	parts := strings.Split(d.Id(), "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return nil, fmt.Errorf("invalid import ID %q: expected <interface>/<vrf>/<destination>, for example vxlan1/default/192.0.2.1", d.Id())
	}
	for i, attribute := range []string{"interface", "vrf", "destination"} {
		if err := d.Set(attribute, parts[i]); err != nil {
			return nil, err
		}
	}
	return []*schema.ResourceData{d}, nil
}

func resourceVtepPeerCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics
	sw := m.(*aoscxgo.Client)

	tmp := vtepPeerFromData(d)
	desired := tmp
	id := vtepPeerID(tmp.Interface, tmp.Vrf, tmp.Destination)
	err := tmp.Create(sw)

	if !tmp.GetStatus() {
		existing := aoscxgo.VtepPeer{Interface: desired.Interface, Vrf: desired.Vrf, Destination: desired.Destination}
		if get_err := existing.Get(sw); get_err != nil {
			return diag.Errorf("Error in Creating VTEP Peer %s: %s", id, err)
		}
		diags = append(diags, existingWarning("VTEP Peer Already Existing", id))
		if err = desired.Update(sw); err != nil {
			return append(diags, diag.Errorf("Error in Updating VTEP Peer %s: %s", id, err)...)
		}
	}

	d.SetId(id)
	return append(diags, resourceVtepPeerRead(ctx, d, m)...)
}

func resourceVtepPeerRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := aoscxgo.VtepPeer{
		Interface:   d.Get("interface").(string),
		Vrf:         d.Get("vrf").(string),
		Destination: d.Get("destination").(string),
	}
	if err := tmp.Get(sw); err != nil {
		d.SetId("")
		return notFoundWarning("VTEP Peer Not Found")
	}

	ids := []interface{}{}
	for _, id := range tmp.VniIDs {
		ids = append(ids, id)
	}
	d.Set("vni_ids", ids)
	return nil
}

func resourceVtepPeerUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := vtepPeerFromData(d)
	if err := tmp.Update(sw); err != nil {
		return diag.Errorf("Error in Updating VTEP Peer %s: %s", d.Id(), err)
	}
	return resourceVtepPeerRead(ctx, d, m)
}

func resourceVtepPeerDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := aoscxgo.VtepPeer{
		Interface:   d.Get("interface").(string),
		Vrf:         d.Get("vrf").(string),
		Destination: d.Get("destination").(string),
	}
	if err := tmp.Delete(sw); err != nil {
		return diag.Errorf("Error in Deleting VTEP Peer %s: %s", d.Id(), err)
	}
	d.SetId("")
	return nil
}
