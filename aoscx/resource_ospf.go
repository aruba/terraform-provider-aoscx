package aoscx

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func ospfVrfSchema(description string) *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeString,
		Optional:    true,
		ForceNew:    true,
		Default:     "default",
		Description: description,
	}
}

func ospfInstanceSchema() *schema.Schema {
	return &schema.Schema{
		Type:         schema.TypeInt,
		Required:     true,
		ForceNew:     true,
		ValidateFunc: validation.IntBetween(1, 63),
		Description:  "ID of the OSPF process (instance tag).",
	}
}

func resourceOspfRouter() *schema.Resource {
	return &schema.Resource{
		Description:   "Resource to configure an OSPFv2 router on AOS-CX switches. Deleting the router also deletes its areas.",
		CreateContext: resourceOspfRouterCreate,
		ReadContext:   resourceOspfRouterRead,
		UpdateContext: resourceOspfRouterUpdate,
		DeleteContext: resourceOspfRouterDelete,
		Importer:      &schema.ResourceImporter{StateContext: importOspfRouter},
		Schema: map[string]*schema.Schema{
			"vrf":          ospfVrfSchema("Name of the VRF of the OSPF router. The VRF must already exist."),
			"instance_tag": ospfInstanceSchema(),
			"router_id": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "",
				Description: "Router ID, in IPv4 address format. When it is empty, the switch chooses one.",
			},
			"maximum_paths": &schema.Schema{
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      4,
				ValidateFunc: validation.IntBetween(1, 64),
				Description:  "Maximum number of equal cost paths used for a prefix.",
			},
			"passive_interface_default": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Set the interfaces passive by default.",
			},
			"auto_cost_ref_bw": &schema.Schema{
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      100000,
				ValidateFunc: validation.IntBetween(1, 4294967),
				Description:  "Reference bandwidth used to compute the cost of the interfaces, in Mbps.",
			},
			"bfd_all_interfaces_enable": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Enable BFD on all the interfaces of the router. Only sent to the switch when set, because some platforms (6200) do not have it.",
			},
			"default_metric": &schema.Schema{
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      25,
				ValidateFunc: validation.IntBetween(1, 16777214),
				Description:  "Default metric of the redistributed routes.",
			},
		},
	}
}

func ospfRouterID(vrf string, tag int) string {
	return vrf + "/" + strconv.Itoa(tag)
}

func ospfRouterFromData(d *schema.ResourceData) aoscxgo.OspfRouter {
	routerID := d.Get("router_id").(string)
	maximumPaths := d.Get("maximum_paths").(int)
	passive := d.Get("passive_interface_default").(bool)
	costRef := d.Get("auto_cost_ref_bw").(int)
	bfdPointer := configuredBool(d, "bfd_all_interfaces_enable")
	metric := d.Get("default_metric").(int)
	return aoscxgo.OspfRouter{
		Vrf:                     d.Get("vrf").(string),
		InstanceTag:             d.Get("instance_tag").(int),
		RouterID:                &routerID,
		MaximumPaths:            &maximumPaths,
		PassiveInterfaceDefault: &passive,
		AutoCostRefBw:           &costRef,
		BfdAllInterfaces:        bfdPointer,
		DefaultMetric:           &metric,
	}
}

// importOspfRouter imports an OSPF router identified by its VRF and instance
// tag, for example default/1.
func importOspfRouter(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	vrf, tagText, found := strings.Cut(d.Id(), "/")
	tag, err := strconv.Atoi(tagText)
	if !found || vrf == "" || err != nil {
		return nil, fmt.Errorf("invalid import ID %q: expected <vrf>/<instance_tag>, for example default/1", d.Id())
	}
	if err := d.Set("vrf", vrf); err != nil {
		return nil, err
	}
	if err := d.Set("instance_tag", tag); err != nil {
		return nil, err
	}
	return []*schema.ResourceData{d}, nil
}

func resourceOspfRouterCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics
	sw := m.(*aoscxgo.Client)

	tmp_router := ospfRouterFromData(d)
	desired := tmp_router
	id := ospfRouterID(tmp_router.Vrf, tmp_router.InstanceTag)

	err := tmp_router.Create(sw)

	if materialized := tmp_router.GetStatus(); !materialized {
		existing := aoscxgo.OspfRouter{Vrf: desired.Vrf, InstanceTag: desired.InstanceTag}
		if get_err := existing.Get(sw); get_err != nil {
			return diag.Errorf("Error in Creating OSPF Router %s: %s", id, err)
		}
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "OSPF Router Already Existing",
			Detail:   id,
		})
		if err = desired.Update(sw); err != nil {
			return append(diags, diag.Errorf("Error in Updating OSPF Router %s: %s", id, err)...)
		}
	}

	d.SetId(id)
	return append(diags, resourceOspfRouterRead(ctx, d, m)...)
}

func resourceOspfRouterRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp_router := aoscxgo.OspfRouter{Vrf: d.Get("vrf").(string), InstanceTag: d.Get("instance_tag").(int)}
	if err := tmp_router.Get(sw); err != nil {
		d.SetId("")
		return diag.Diagnostics{{
			Severity: diag.Warning,
			Summary:  "OSPF Router Not Found",
			Detail:   "OSPF Router Not Found",
		}}
	}

	d.Set("router_id", *tmp_router.RouterID)
	if tmp_router.MaximumPaths != nil {
		d.Set("maximum_paths", *tmp_router.MaximumPaths)
	}
	if tmp_router.PassiveInterfaceDefault != nil {
		d.Set("passive_interface_default", *tmp_router.PassiveInterfaceDefault)
	}
	if tmp_router.AutoCostRefBw != nil {
		d.Set("auto_cost_ref_bw", *tmp_router.AutoCostRefBw)
	}
	if tmp_router.BfdAllInterfaces != nil {
		d.Set("bfd_all_interfaces_enable", *tmp_router.BfdAllInterfaces)
	}
	if tmp_router.DefaultMetric != nil {
		d.Set("default_metric", *tmp_router.DefaultMetric)
	}
	return nil
}

func resourceOspfRouterUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp_router := ospfRouterFromData(d)
	if err := tmp_router.Update(sw); err != nil {
		return diag.Errorf("Error in Updating OSPF Router %s: %s", d.Id(), err)
	}
	return resourceOspfRouterRead(ctx, d, m)
}

func resourceOspfRouterDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp_router := aoscxgo.OspfRouter{Vrf: d.Get("vrf").(string), InstanceTag: d.Get("instance_tag").(int)}
	if err := tmp_router.Delete(sw); err != nil {
		return diag.Errorf("Error in Deleting OSPF Router %s: %s", d.Id(), err)
	}
	d.SetId("")
	return nil
}

func resourceOspfArea() *schema.Resource {
	return &schema.Resource{
		Description:   "Resource to configure an area of an OSPFv2 router on AOS-CX switches. The OSPF router must already exist.",
		CreateContext: resourceOspfAreaCreate,
		ReadContext:   resourceOspfAreaRead,
		UpdateContext: resourceOspfAreaUpdate,
		DeleteContext: resourceOspfAreaDelete,
		Importer:      &schema.ResourceImporter{StateContext: importOspfArea},
		Schema: map[string]*schema.Schema{
			"vrf":          ospfVrfSchema("Name of the VRF of the OSPF router."),
			"instance_tag": ospfInstanceSchema(),
			"area_id": &schema.Schema{
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "ID of the area in the dotted format, for example 0.0.0.1.",
			},
			"area_type": &schema.Schema{
				Type:         schema.TypeString,
				Optional:     true,
				Default:      "default",
				ValidateFunc: validation.StringInSlice([]string{"default", "nssa", "nssa_no_summary", "stub", "stub_no_summary"}, false),
				Description:  "Type of the area: default, nssa, nssa_no_summary, stub or stub_no_summary.",
			},
		},
	}
}

func ospfAreaID(vrf string, tag int, area string) string {
	return ospfRouterID(vrf, tag) + "/" + area
}

func ospfAreaFromData(d *schema.ResourceData) aoscxgo.OspfArea {
	return aoscxgo.OspfArea{
		Vrf:         d.Get("vrf").(string),
		InstanceTag: d.Get("instance_tag").(int),
		AreaID:      d.Get("area_id").(string),
		AreaType:    d.Get("area_type").(string),
	}
}

// importOspfArea imports an area identified by its VRF, the instance tag of its
// router and its ID, for example default/1/0.0.0.1.
func importOspfArea(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	parts := strings.SplitN(d.Id(), "/", 3)
	var tag int
	var err error
	if len(parts) == 3 {
		tag, err = strconv.Atoi(parts[1])
	}
	if len(parts) != 3 || parts[0] == "" || parts[2] == "" || err != nil {
		return nil, fmt.Errorf("invalid import ID %q: expected <vrf>/<instance_tag>/<area_id>, for example default/1/0.0.0.1", d.Id())
	}
	d.Set("vrf", parts[0])
	d.Set("instance_tag", tag)
	d.Set("area_id", parts[2])
	return []*schema.ResourceData{d}, nil
}

func resourceOspfAreaCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics
	sw := m.(*aoscxgo.Client)

	tmp_area := ospfAreaFromData(d)
	desired := tmp_area
	id := ospfAreaID(tmp_area.Vrf, tmp_area.InstanceTag, tmp_area.AreaID)

	err := tmp_area.Create(sw)

	if materialized := tmp_area.GetStatus(); !materialized {
		existing := aoscxgo.OspfArea{Vrf: desired.Vrf, InstanceTag: desired.InstanceTag, AreaID: desired.AreaID}
		if get_err := existing.Get(sw); get_err != nil {
			return diag.Errorf("Error in Creating OSPF Area %s: %s", id, err)
		}
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "OSPF Area Already Existing",
			Detail:   id,
		})
		if err = desired.Update(sw); err != nil {
			return append(diags, diag.Errorf("Error in Updating OSPF Area %s: %s", id, err)...)
		}
	}

	d.SetId(id)
	return append(diags, resourceOspfAreaRead(ctx, d, m)...)
}

func resourceOspfAreaRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp_area := aoscxgo.OspfArea{Vrf: d.Get("vrf").(string), InstanceTag: d.Get("instance_tag").(int), AreaID: d.Get("area_id").(string)}
	if err := tmp_area.Get(sw); err != nil {
		d.SetId("")
		return diag.Diagnostics{{
			Severity: diag.Warning,
			Summary:  "OSPF Area Not Found",
			Detail:   "OSPF Area Not Found",
		}}
	}
	d.Set("area_type", tmp_area.AreaType)
	return nil
}

func resourceOspfAreaUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp_area := ospfAreaFromData(d)
	if err := tmp_area.Update(sw); err != nil {
		return diag.Errorf("Error in Updating OSPF Area %s: %s", d.Id(), err)
	}
	return resourceOspfAreaRead(ctx, d, m)
}

func resourceOspfAreaDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp_area := aoscxgo.OspfArea{Vrf: d.Get("vrf").(string), InstanceTag: d.Get("instance_tag").(int), AreaID: d.Get("area_id").(string)}
	if err := tmp_area.Delete(sw); err != nil {
		return diag.Errorf("Error in Deleting OSPF Area %s: %s", d.Id(), err)
	}
	d.SetId("")
	return nil
}

func resourceOspfInterface() *schema.Resource {
	intAttr := func(def, min, max int, description string) *schema.Schema {
		return &schema.Schema{
			Type:         schema.TypeInt,
			Optional:     true,
			Default:      def,
			ValidateFunc: validation.IntBetween(min, max),
			Description:  description,
		}
	}
	return &schema.Resource{
		Description:   "Resource to enable OSPFv2 on an interface in an area on AOS-CX switches. The interface must be a Layer 3 interface of the VRF of the router, and the area must already exist. The settings are stored on the interface, so they stay on the switch when this resource is destroyed.",
		CreateContext: resourceOspfInterfaceCreate,
		ReadContext:   resourceOspfInterfaceRead,
		UpdateContext: resourceOspfInterfaceUpdate,
		DeleteContext: resourceOspfInterfaceDelete,
		Importer:      &schema.ResourceImporter{StateContext: importOspfInterface},
		Schema: map[string]*schema.Schema{
			"vrf":          ospfVrfSchema("Name of the VRF of the OSPF router."),
			"instance_tag": ospfInstanceSchema(),
			"area_id": &schema.Schema{
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "ID of the area in the dotted format, for example 0.0.0.1.",
			},
			"interface_name": &schema.Schema{
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "Name of the interface, for example 1/1/2, vlan10 or loopback0.",
			},
			"cost": intAttr(0, 0, 65535, "Output cost of the interface. 0 removes the configured cost, so the cost is computed from the bandwidth. The switch does not keep a cost on loopback interfaces."),
			"type": &schema.Schema{
				Type:         schema.TypeString,
				Optional:     true,
				Default:      "none",
				ValidateFunc: validation.StringInSlice([]string{"none", "broadcast", "nbma", "point_to_point", "point_to_multipoint"}, false),
				Description:  "Network type of the interface: none, broadcast, nbma, point_to_point or point_to_multipoint.",
			},
			"shutdown": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Administratively shut OSPF down on the interface.",
			},
			"priority": intAttr(1, 0, 255, "Router priority used in the designated router election."),
			"bfd": &schema.Schema{
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.StringInSlice([]string{"enable", "disable", "default"}, false),
				Description:  "Override of the BFD mode of the router for this interface: enable, disable or default. Only sent to the switch when set, because some platforms (6200) do not have it.",
			},
			"hello_interval":      intAttr(10, 1, 65535, "Interval between hello packets, in seconds."),
			"dead_interval":       intAttr(40, 1, 65535, "Time after which a silent neighbor is declared down, in seconds."),
			"retransmit_interval": intAttr(5, 1, 3600, "Interval between LSA retransmissions, in seconds."),
			"transmit_delay":      intAttr(1, 1, 3600, "Estimated time to transmit an LSA to a neighbor, in seconds."),
		},
	}
}

func ospfInterfaceID(vrf string, tag int, area, name string) string {
	return ospfAreaID(vrf, tag, area) + "/" + name
}

func ospfInterfaceFromData(d *schema.ResourceData) aoscxgo.OspfInterface {
	cost := d.Get("cost").(int)
	ifType := d.Get("type").(string)
	shutdown := d.Get("shutdown").(bool)
	priority := d.Get("priority").(int)
	var bfd *string
	if isConfigured(d, "bfd") {
		value := d.Get("bfd").(string)
		bfd = &value
	}
	hello := d.Get("hello_interval").(int)
	dead := d.Get("dead_interval").(int)
	retransmit := d.Get("retransmit_interval").(int)
	delay := d.Get("transmit_delay").(int)
	return aoscxgo.OspfInterface{
		Vrf:                d.Get("vrf").(string),
		InstanceTag:        d.Get("instance_tag").(int),
		AreaID:             d.Get("area_id").(string),
		InterfaceName:      d.Get("interface_name").(string),
		Cost:               &cost,
		Type:               &ifType,
		Shutdown:           &shutdown,
		Priority:           &priority,
		Bfd:                bfd,
		HelloInterval:      &hello,
		DeadInterval:       &dead,
		RetransmitInterval: &retransmit,
		TransmitDelay:      &delay,
	}
}

// importOspfInterface imports an OSPF interface identified by its VRF, the
// instance tag of its router, its area and its name, for example
// default/1/0.0.0.0/1/1/2.
func importOspfInterface(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	parts := strings.SplitN(d.Id(), "/", 4)
	var tag int
	var err error
	if len(parts) == 4 {
		tag, err = strconv.Atoi(parts[1])
	}
	if len(parts) != 4 || parts[0] == "" || parts[2] == "" || parts[3] == "" || err != nil {
		return nil, fmt.Errorf("invalid import ID %q: expected <vrf>/<instance_tag>/<area_id>/<interface>, for example default/1/0.0.0.0/1/1/2", d.Id())
	}
	d.Set("vrf", parts[0])
	d.Set("instance_tag", tag)
	d.Set("area_id", parts[2])
	d.Set("interface_name", parts[3])
	return []*schema.ResourceData{d}, nil
}

func resourceOspfInterfaceCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics
	sw := m.(*aoscxgo.Client)

	tmp_interface := ospfInterfaceFromData(d)
	desired := tmp_interface
	id := ospfInterfaceID(tmp_interface.Vrf, tmp_interface.InstanceTag, tmp_interface.AreaID, tmp_interface.InterfaceName)

	err := tmp_interface.Create(sw)

	if materialized := tmp_interface.GetStatus(); !materialized {
		existing := aoscxgo.OspfInterface{Vrf: desired.Vrf, InstanceTag: desired.InstanceTag, AreaID: desired.AreaID, InterfaceName: desired.InterfaceName}
		if get_err := existing.Get(sw); get_err != nil {
			return diag.Errorf("Error in Creating OSPF Interface %s: %s", id, err)
		}
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "OSPF Interface Already Existing",
			Detail:   id,
		})
		if err = desired.Update(sw); err != nil {
			return append(diags, diag.Errorf("Error in Updating OSPF Interface %s: %s", id, err)...)
		}
	}

	d.SetId(id)
	return append(diags, resourceOspfInterfaceRead(ctx, d, m)...)
}

func resourceOspfInterfaceRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp_interface := aoscxgo.OspfInterface{
		Vrf:           d.Get("vrf").(string),
		InstanceTag:   d.Get("instance_tag").(int),
		AreaID:        d.Get("area_id").(string),
		InterfaceName: d.Get("interface_name").(string),
	}
	if err := tmp_interface.Get(sw); err != nil {
		d.SetId("")
		return diag.Diagnostics{{
			Severity: diag.Warning,
			Summary:  "OSPF Interface Not Found",
			Detail:   "OSPF Interface Not Found",
		}}
	}

	d.Set("cost", *tmp_interface.Cost)
	d.Set("type", *tmp_interface.Type)
	for key, value := range map[string]*int{
		"priority": tmp_interface.Priority, "hello_interval": tmp_interface.HelloInterval,
		"dead_interval": tmp_interface.DeadInterval, "retransmit_interval": tmp_interface.RetransmitInterval,
		"transmit_delay": tmp_interface.TransmitDelay,
	} {
		if value != nil {
			d.Set(key, *value)
		}
	}
	if tmp_interface.Shutdown != nil {
		d.Set("shutdown", *tmp_interface.Shutdown)
	}
	if tmp_interface.Bfd != nil {
		d.Set("bfd", *tmp_interface.Bfd)
	}
	return nil
}

func resourceOspfInterfaceUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp_interface := ospfInterfaceFromData(d)
	if err := tmp_interface.Update(sw); err != nil {
		return diag.Errorf("Error in Updating OSPF Interface %s: %s", d.Id(), err)
	}
	return resourceOspfInterfaceRead(ctx, d, m)
}

func resourceOspfInterfaceDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp_interface := aoscxgo.OspfInterface{
		Vrf:           d.Get("vrf").(string),
		InstanceTag:   d.Get("instance_tag").(int),
		AreaID:        d.Get("area_id").(string),
		InterfaceName: d.Get("interface_name").(string),
	}
	if err := tmp_interface.Delete(sw); err != nil {
		return diag.Errorf("Error in Deleting OSPF Interface %s: %s", d.Id(), err)
	}
	d.SetId("")
	return nil
}
