package aoscx

import (
	"context"
	"fmt"
	"sort"
	"strconv"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

var evpnSuppressionModes = []string{"enable", "disable", "global"}

func evpnStringSetSchema(description string) *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeSet,
		Optional:    true,
		Elem:        &schema.Schema{Type: schema.TypeString},
		Description: description,
	}
}

func evpnModeSchema(description string) *schema.Schema {
	return &schema.Schema{
		Type:         schema.TypeString,
		Optional:     true,
		Default:      "global",
		ValidateFunc: validation.StringInSlice(evpnSuppressionModes, false),
		Description:  description,
	}
}

func evpnRdSchema() *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeString,
		Optional:    true,
		Default:     "",
		Description: "Route distinguisher: auto, ASN:NN or IP:NN. When it is empty, no route distinguisher is configured.",
	}
}

func setToSortedStrings(set *schema.Set) []string {
	result := []string{}
	for _, item := range set.List() {
		result = append(result, item.(string))
	}
	sort.Strings(result)
	return result
}

func stringsToSet(items []string) []interface{} {
	result := []interface{}{}
	for _, item := range items {
		result = append(result, item)
	}
	return result
}

func resourceEvpn() *schema.Resource {
	return &schema.Resource{
		Description: "Resource to configure the global EVPN settings of AOS-CX switches. " +
			"There is a single EVPN configuration per switch, so it cannot be created or deleted: " +
			"destroying the resource only removes it from the Terraform state and leaves the switch unchanged.",
		CreateContext: resourceEvpnCreate,
		ReadContext:   resourceEvpnRead,
		UpdateContext: resourceEvpnUpdate,
		DeleteContext: resourceEvpnDelete,
		Importer: &schema.ResourceImporter{StateContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
			if d.Id() != "evpn" {
				return nil, fmt.Errorf("invalid import ID %q: expected evpn", d.Id())
			}
			return []*schema.ResourceData{d}, nil
		}},
		Schema: map[string]*schema.Schema{
			"arp_suppression_enable": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Enable ARP suppression globally.",
			},
			"nd_suppression_enable": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Enable ND suppression globally.",
			},
			"arp_suppression_extended_enable": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Enable ARP suppression extended globally. It cannot be enabled together with arp_suppression_enable.",
			},
			"nd_suppression_extended_enable": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Enable ND suppression extended globally. It cannot be enabled together with nd_suppression_enable.",
			},
			"mac_move_count": &schema.Schema{
				Type:        schema.TypeInt,
				Optional:    true,
				Default:     5,
				Description: "Maximum number of MAC moves allowed within the MAC move interval before the MAC address is frozen.",
			},
			"mac_move_timer": &schema.Schema{
				Type:        schema.TypeInt,
				Optional:    true,
				Default:     180,
				Description: "Length of the MAC move detection interval, in seconds.",
			},
			"redistribute_local_mac": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Redistribute the local MAC addresses into EVPN.",
			},
			"redistribute_local_svi": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Redistribute the local SVI addresses into EVPN.",
			},
		},
	}
}

func evpnFromData(d *schema.ResourceData) aoscxgo.Evpn {
	arp := d.Get("arp_suppression_enable").(bool)
	nd := d.Get("nd_suppression_enable").(bool)
	arpExtended := d.Get("arp_suppression_extended_enable").(bool)
	ndExtended := d.Get("nd_suppression_extended_enable").(bool)
	count := d.Get("mac_move_count").(int)
	timer := d.Get("mac_move_timer").(int)
	mac := d.Get("redistribute_local_mac").(bool)
	svi := d.Get("redistribute_local_svi").(bool)
	return aoscxgo.Evpn{
		ArpSuppression:         &arp,
		NdSuppression:          &nd,
		ArpSuppressionExtended: &arpExtended,
		NdSuppressionExtended:  &ndExtended,
		MacMoveCount:           &count,
		MacMoveTimer:           &timer,
		RedistributeLocalMac:   &mac,
		RedistributeLocalSvi:   &svi,
	}
}

func resourceEvpnCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := evpnFromData(d)
	if err := tmp.Update(sw); err != nil {
		return diag.Errorf("Error in Configuring EVPN: %s", err)
	}
	d.SetId("evpn")
	return resourceEvpnRead(ctx, d, m)
}

func resourceEvpnRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := aoscxgo.Evpn{}
	if err := tmp.Get(sw); err != nil {
		d.SetId("")
		return notFoundWarning("EVPN Not Found")
	}

	if tmp.ArpSuppression != nil {
		d.Set("arp_suppression_enable", *tmp.ArpSuppression)
	}
	if tmp.NdSuppression != nil {
		d.Set("nd_suppression_enable", *tmp.NdSuppression)
	}
	if tmp.ArpSuppressionExtended != nil {
		d.Set("arp_suppression_extended_enable", *tmp.ArpSuppressionExtended)
	}
	if tmp.NdSuppressionExtended != nil {
		d.Set("nd_suppression_extended_enable", *tmp.NdSuppressionExtended)
	}
	if tmp.MacMoveCount != nil {
		d.Set("mac_move_count", *tmp.MacMoveCount)
	}
	if tmp.MacMoveTimer != nil {
		d.Set("mac_move_timer", *tmp.MacMoveTimer)
	}
	if tmp.RedistributeLocalMac != nil {
		d.Set("redistribute_local_mac", *tmp.RedistributeLocalMac)
	}
	if tmp.RedistributeLocalSvi != nil {
		d.Set("redistribute_local_svi", *tmp.RedistributeLocalSvi)
	}
	return nil
}

func resourceEvpnUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := evpnFromData(d)
	if err := tmp.Update(sw); err != nil {
		return diag.Errorf("Error in Updating EVPN: %s", err)
	}
	return resourceEvpnRead(ctx, d, m)
}

func resourceEvpnDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	d.SetId("")
	return nil
}

func resourceEvpnVlan() *schema.Resource {
	return &schema.Resource{
		Description:   "Resource to configure the EVPN settings of a VLAN on AOS-CX switches. The VLAN must already exist.",
		CreateContext: resourceEvpnVlanCreate,
		ReadContext:   resourceEvpnVlanRead,
		UpdateContext: resourceEvpnVlanUpdate,
		DeleteContext: resourceEvpnVlanDelete,
		Importer:      importByVlanID(""),
		Schema: map[string]*schema.Schema{
			"vlan_id": &schema.Schema{
				Type:         schema.TypeInt,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validation.IntBetween(1, 4094),
				Description:  "ID of the VLAN.",
			},
			"rd":                   evpnRdSchema(),
			"import_route_targets": evpnStringSetSchema("Import route targets, ASN:NN or IP:NN, or auto."),
			"export_route_targets": evpnStringSetSchema("Export route targets, ASN:NN or IP:NN, or auto."),
			"redistribute_host_route": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Redistribute the host routes into EVPN.",
			},
			"redistribute_type_5": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Redistribute the routes as EVPN type 5 routes. Only sent to the switch when set, because some platforms do not have it.",
			},
			"arp_suppression":                  evpnModeSchema("ARP suppression of the VLAN: enable, disable, or global to use the global setting."),
			"arp_suppression_extended":         evpnModeSchema("ARP suppression extended of the VLAN: enable, disable, or global to use the global setting."),
			"nd_suppression":                   evpnModeSchema("ND suppression of the VLAN: enable, disable, or global to use the global setting."),
			"nd_suppression_extended":          evpnModeSchema("ND suppression extended of the VLAN: enable, disable, or global to use the global setting."),
			"arp_suppression_exclude":          evpnStringSetSchema("IP addresses excluded from the ARP suppression."),
			"arp_suppression_extended_exclude": evpnStringSetSchema("IP addresses excluded from the ARP suppression extended."),
			"nd_suppression_exclude":           evpnStringSetSchema("IP addresses excluded from the ND suppression."),
			"nd_suppression_extended_exclude":  evpnStringSetSchema("IP addresses excluded from the ND suppression extended."),
		},
	}
}

func evpnVlanFromData(d *schema.ResourceData) aoscxgo.EvpnVlan {
	rd := d.Get("rd").(string)
	host := d.Get("redistribute_host_route").(bool)
	type5 := configuredBool(d, "redistribute_type_5")
	arp := d.Get("arp_suppression").(string)
	arpExtended := d.Get("arp_suppression_extended").(string)
	nd := d.Get("nd_suppression").(string)
	ndExtended := d.Get("nd_suppression_extended").(string)
	return aoscxgo.EvpnVlan{
		Vlan:                         d.Get("vlan_id").(int),
		Rd:                           &rd,
		ImportRouteTargets:           setToSortedStrings(d.Get("import_route_targets").(*schema.Set)),
		ExportRouteTargets:           setToSortedStrings(d.Get("export_route_targets").(*schema.Set)),
		RedistributeHost:             &host,
		RedistributeType5:            type5,
		ArpSuppression:               &arp,
		ArpSuppressionExtended:       &arpExtended,
		NdSuppression:                &nd,
		NdSuppressionExtended:        &ndExtended,
		ArpSuppressionExempt:         setToSortedStrings(d.Get("arp_suppression_exclude").(*schema.Set)),
		ArpSuppressionExtendedExempt: setToSortedStrings(d.Get("arp_suppression_extended_exclude").(*schema.Set)),
		NdSuppressionExempt:          setToSortedStrings(d.Get("nd_suppression_exclude").(*schema.Set)),
		NdSuppressionExtendedExempt:  setToSortedStrings(d.Get("nd_suppression_extended_exclude").(*schema.Set)),
	}
}

func resourceEvpnVlanCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics
	sw := m.(*aoscxgo.Client)

	tmp := evpnVlanFromData(d)
	desired := tmp
	id := strconv.Itoa(desired.Vlan)
	err := tmp.Create(sw)

	if !tmp.GetStatus() {
		existing := aoscxgo.EvpnVlan{Vlan: desired.Vlan}
		if get_err := existing.Get(sw); get_err != nil {
			return diag.Errorf("Error in Creating EVPN VLAN %s: %s", id, err)
		}
		diags = append(diags, existingWarning("EVPN VLAN Already Existing", id))
		if err = desired.Update(sw); err != nil {
			return append(diags, diag.Errorf("Error in Updating EVPN VLAN %s: %s", id, err)...)
		}
	}

	d.SetId(id)
	return append(diags, resourceEvpnVlanRead(ctx, d, m)...)
}

func resourceEvpnVlanRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := aoscxgo.EvpnVlan{Vlan: d.Get("vlan_id").(int)}
	if err := tmp.Get(sw); err != nil {
		d.SetId("")
		return notFoundWarning("EVPN VLAN Not Found")
	}

	d.Set("rd", *tmp.Rd)
	d.Set("import_route_targets", stringsToSet(tmp.ImportRouteTargets))
	d.Set("export_route_targets", stringsToSet(tmp.ExportRouteTargets))
	d.Set("redistribute_host_route", *tmp.RedistributeHost)
	if tmp.RedistributeType5 != nil {
		d.Set("redistribute_type_5", *tmp.RedistributeType5)
	}
	d.Set("arp_suppression", *tmp.ArpSuppression)
	d.Set("arp_suppression_extended", *tmp.ArpSuppressionExtended)
	d.Set("nd_suppression", *tmp.NdSuppression)
	d.Set("nd_suppression_extended", *tmp.NdSuppressionExtended)
	d.Set("arp_suppression_exclude", stringsToSet(tmp.ArpSuppressionExempt))
	d.Set("arp_suppression_extended_exclude", stringsToSet(tmp.ArpSuppressionExtendedExempt))
	d.Set("nd_suppression_exclude", stringsToSet(tmp.NdSuppressionExempt))
	d.Set("nd_suppression_extended_exclude", stringsToSet(tmp.NdSuppressionExtendedExempt))
	return nil
}

func resourceEvpnVlanUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := evpnVlanFromData(d)
	if err := tmp.Update(sw); err != nil {
		return diag.Errorf("Error in Updating EVPN VLAN %s: %s", d.Id(), err)
	}
	return resourceEvpnVlanRead(ctx, d, m)
}

func resourceEvpnVlanDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := aoscxgo.EvpnVlan{Vlan: d.Get("vlan_id").(int)}
	if err := tmp.Delete(sw); err != nil {
		return diag.Errorf("Error in Deleting EVPN VLAN %s: %s", d.Id(), err)
	}
	d.SetId("")
	return nil
}

func resourceEvpnVlanAwareBundle() *schema.Resource {
	return &schema.Resource{
		Description:   "Resource to configure an EVPN VLAN-aware bundle on AOS-CX switches. The VLANs of the bundle must already exist.",
		CreateContext: resourceEvpnBundleCreate,
		ReadContext:   resourceEvpnBundleRead,
		UpdateContext: resourceEvpnBundleUpdate,
		DeleteContext: resourceEvpnBundleDelete,
		Importer:      importByName("bundle_name"),
		Schema: map[string]*schema.Schema{
			"bundle_name": &schema.Schema{
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "Name of the bundle.",
			},
			"rd":                   evpnRdSchema(),
			"import_route_targets": evpnStringSetSchema("Import route targets, ASN:NN or IP:NN, or auto."),
			"export_route_targets": evpnStringSetSchema("Export route targets, ASN:NN or IP:NN, or auto."),
			"redistribute_host_route": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Redistribute the host routes into EVPN.",
			},
			"redistribute_type_5": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Computed:    true,
				Description: "Redistribute the routes as EVPN type 5 routes. Only sent to the switch when set, because some platforms do not have it.",
			},
			"disable": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Administratively disable the bundle.",
			},
			"vlan_ethernet_tags": &schema.Schema{
				Type:        schema.TypeMap,
				Optional:    true,
				Elem:        &schema.Schema{Type: schema.TypeInt},
				Description: "VLANs of the bundle: the keys are the VLAN IDs and the values are their Ethernet tags.",
			},
		},
	}
}

func evpnBundleFromData(d *schema.ResourceData) (aoscxgo.EvpnVlanAwareBundle, error) {
	rd := d.Get("rd").(string)
	host := d.Get("redistribute_host_route").(bool)
	type5 := configuredBool(d, "redistribute_type_5")
	disable := d.Get("disable").(bool)
	tags := map[int]int{}
	for key, tag := range d.Get("vlan_ethernet_tags").(map[string]interface{}) {
		vlan, err := strconv.Atoi(key)
		if err != nil || vlan < 1 || vlan > 4094 {
			return aoscxgo.EvpnVlanAwareBundle{}, fmt.Errorf("invalid VLAN ID %q in vlan_ethernet_tags", key)
		}
		tags[vlan] = tag.(int)
	}
	return aoscxgo.EvpnVlanAwareBundle{
		BundleName:         d.Get("bundle_name").(string),
		Rd:                 &rd,
		ImportRouteTargets: setToSortedStrings(d.Get("import_route_targets").(*schema.Set)),
		ExportRouteTargets: setToSortedStrings(d.Get("export_route_targets").(*schema.Set)),
		RedistributeHost:   &host,
		RedistributeType5:  type5,
		Disable:            &disable,
		VlanEthernetTags:   tags,
	}, nil
}

func resourceEvpnBundleCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics
	sw := m.(*aoscxgo.Client)

	tmp, convErr := evpnBundleFromData(d)
	if convErr != nil {
		return diag.FromErr(convErr)
	}
	desired := tmp
	id := desired.BundleName
	err := tmp.Create(sw)

	if !tmp.GetStatus() {
		existing := aoscxgo.EvpnVlanAwareBundle{BundleName: id}
		if get_err := existing.Get(sw); get_err != nil {
			return diag.Errorf("Error in Creating EVPN VLAN-aware Bundle %s: %s", id, err)
		}
		diags = append(diags, existingWarning("EVPN VLAN-aware Bundle Already Existing", id))
		if err = desired.Update(sw); err != nil {
			return append(diags, diag.Errorf("Error in Updating EVPN VLAN-aware Bundle %s: %s", id, err)...)
		}
	}

	d.SetId(id)
	return append(diags, resourceEvpnBundleRead(ctx, d, m)...)
}

func resourceEvpnBundleRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := aoscxgo.EvpnVlanAwareBundle{BundleName: d.Get("bundle_name").(string)}
	if err := tmp.Get(sw); err != nil {
		d.SetId("")
		return notFoundWarning("EVPN VLAN-aware Bundle Not Found")
	}

	d.Set("rd", *tmp.Rd)
	d.Set("import_route_targets", stringsToSet(tmp.ImportRouteTargets))
	d.Set("export_route_targets", stringsToSet(tmp.ExportRouteTargets))
	d.Set("redistribute_host_route", *tmp.RedistributeHost)
	if tmp.RedistributeType5 != nil {
		d.Set("redistribute_type_5", *tmp.RedistributeType5)
	}
	d.Set("disable", *tmp.Disable)
	tags := map[string]interface{}{}
	for vlan, tag := range tmp.VlanEthernetTags {
		tags[strconv.Itoa(vlan)] = tag
	}
	d.Set("vlan_ethernet_tags", tags)
	return nil
}

func resourceEvpnBundleUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp, convErr := evpnBundleFromData(d)
	if convErr != nil {
		return diag.FromErr(convErr)
	}
	if err := tmp.Update(sw); err != nil {
		return diag.Errorf("Error in Updating EVPN VLAN-aware Bundle %s: %s", d.Id(), err)
	}
	return resourceEvpnBundleRead(ctx, d, m)
}

func resourceEvpnBundleDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	sw := m.(*aoscxgo.Client)

	tmp := aoscxgo.EvpnVlanAwareBundle{BundleName: d.Get("bundle_name").(string)}
	if err := tmp.Delete(sw); err != nil {
		return diag.Errorf("Error in Deleting EVPN VLAN-aware Bundle %s: %s", d.Id(), err)
	}
	d.SetId("")
	return nil
}
