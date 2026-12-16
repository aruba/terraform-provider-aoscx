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

// bgpFamilies maps the attribute prefixes to the address families of the switch.
var bgpFamilies = map[string]string{
	"ipv4": "ipv4-unicast",
	"ipv6": "ipv6-unicast",
}

func bgpSetSchema(description string) *schema.Schema {
	return &schema.Schema{
		Type:        schema.TypeSet,
		Optional:    true,
		Elem:        &schema.Schema{Type: schema.TypeString},
		Description: description,
	}
}

func resourceBgpRouter() *schema.Resource {
	return &schema.Resource{
		Description:   "Resource to configure a BGP router on AOS-CX switches. The switch accepts a single AS number for all its VRFs. Deleting the router also deletes its neighbors.",
		CreateContext: resourceBgpRouterCreate,
		ReadContext:   resourceBgpRouterRead,
		UpdateContext: resourceBgpRouterUpdate,
		DeleteContext: resourceBgpRouterDelete,
		Importer: &schema.ResourceImporter{
			StateContext: importBgpRouter,
		},
		Schema: map[string]*schema.Schema{
			"vrf": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				ForceNew:    true,
				Default:     "default",
				Description: "Name of the VRF of the BGP router. The VRF must already exist.",
			},
			"asn": &schema.Schema{
				Type:         schema.TypeInt,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validation.IntBetween(1, 4294967295),
				Description:  "AS number of the BGP router.",
			},
			"router_id": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "BGP router ID, in IPv4 address format. The switch chooses one when it is not set.",
			},
			"maximum_paths": &schema.Schema{
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      4,
				ValidateFunc: validation.IntBetween(1, 64),
				Description:  "Maximum number of equal cost paths used for a prefix.",
			},
			"log_neighbor_changes": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Log the changes of state of the neighbors.",
			},
			"fast_external_fallover": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     true,
				Description: "Immediately reset the sessions of the directly connected eBGP neighbors when their link goes down.",
			},
			"deterministic_med": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Compare the MED of the paths of a same AS.",
			},
			"always_compare_med": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Compare the MED of the paths from different ASes.",
			},
			"keepalive_timer": &schema.Schema{
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      60,
				ValidateFunc: validation.IntBetween(0, 65535),
				Description:  "Default keepalive interval of the sessions, in seconds.",
			},
			"holdtime_timer": &schema.Schema{
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      180,
				ValidateFunc: validation.IntBetween(0, 65535),
				Description:  "Default hold time of the sessions, in seconds.",
			},
			"ipv4_networks":     bgpSetSchema("IPv4 prefixes advertised by the router (network command of the IPv4 unicast address family). Prefixes that are not listed are removed."),
			"ipv6_networks":     bgpSetSchema("IPv6 prefixes advertised by the router (network command of the IPv6 unicast address family). Prefixes that are not listed are removed."),
			"ipv4_redistribute": bgpSetSchema("Route sources redistributed in the IPv4 unicast address family, for example connected, static, ospf or local-loopback. Sources that are not listed are removed."),
			"ipv6_redistribute": bgpSetSchema("Route sources redistributed in the IPv6 unicast address family, for example connected, static, ospf or local-loopback. Sources that are not listed are removed."),
		},
	}
}

func bgpRouterID(vrf string, asn int) string {
	return vrf + "/" + strconv.Itoa(asn)
}

func bgpStringSet(d *schema.ResourceData, key string) []string {
	items := []string{}
	for _, item := range d.Get(key).(*schema.Set).List() {
		items = append(items, item.(string))
	}
	return items
}

func bgpRouterFromData(d *schema.ResourceData) aoscxgo.BgpRouter {
	maximumPaths := d.Get("maximum_paths").(int)
	logNeighborChanges := d.Get("log_neighbor_changes").(bool)
	fastExternalFallover := d.Get("fast_external_fallover").(bool)
	deterministicMed := d.Get("deterministic_med").(bool)
	alwaysCompareMed := d.Get("always_compare_med").(bool)
	keepalive := d.Get("keepalive_timer").(int)
	holdtime := d.Get("holdtime_timer").(int)

	router := aoscxgo.BgpRouter{
		Vrf:                  d.Get("vrf").(string),
		Asn:                  d.Get("asn").(int),
		RouterID:             d.Get("router_id").(string),
		MaximumPaths:         &maximumPaths,
		LogNeighborChanges:   &logNeighborChanges,
		FastExternalFallover: &fastExternalFallover,
		DeterministicMed:     &deterministicMed,
		AlwaysCompareMed:     &alwaysCompareMed,
		KeepaliveTimer:       &keepalive,
		HoldtimeTimer:        &holdtime,
		Networks:             map[string][]string{},
		Redistribute:         map[string][]string{},
	}
	for prefix, family := range bgpFamilies {
		if items := bgpStringSet(d, prefix+"_networks"); len(items) > 0 {
			router.Networks[family] = items
		}
		if items := bgpStringSet(d, prefix+"_redistribute"); len(items) > 0 {
			router.Redistribute[family] = items
		}
	}
	return router
}

// importBgpRouter imports a BGP router identified by its VRF and AS number,
// for example default/65001.
func importBgpRouter(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	vrf, asnText, found := strings.Cut(d.Id(), "/")
	asn, err := strconv.Atoi(asnText)
	if !found || vrf == "" || err != nil {
		return nil, fmt.Errorf("invalid import ID %q: expected <vrf>/<asn>, for example default/65001", d.Id())
	}
	if err := d.Set("vrf", vrf); err != nil {
		return nil, err
	}
	if err := d.Set("asn", asn); err != nil {
		return nil, err
	}
	return []*schema.ResourceData{d}, nil
}

func resourceBgpRouterCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_router := bgpRouterFromData(d)
	desired := tmp_router
	id := bgpRouterID(tmp_router.Vrf, tmp_router.Asn)

	err := tmp_router.Create(sw)

	if materialized := tmp_router.GetStatus(); !materialized {

		existing := aoscxgo.BgpRouter{Vrf: desired.Vrf, Asn: desired.Asn}
		if get_err := existing.Get(sw); get_err != nil {
			diags = append(diags, diag.Errorf("Error in Creating BGP Router %s: %s", id, err)...)
			return diags
		}

		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "BGP Router Already Existing",
			Detail:   id,
		})

		if err = desired.Update(sw); err != nil {
			diags = append(diags, diag.Errorf("Error in Updating BGP Router %s: %s", id, err)...)
			return diags
		}
	}

	d.SetId(id)

	return append(diags, resourceBgpRouterRead(ctx, d, m)...)
}

func resourceBgpRouterRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_router := aoscxgo.BgpRouter{
		Vrf: d.Get("vrf").(string),
		Asn: d.Get("asn").(int),
	}

	if err := tmp_router.Get(sw); err != nil {
		// Failure in BGP router retrieval
		d.SetId("")
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "BGP Router Not Found",
			Detail:   "BGP Router Not Found",
		})
		return diags
	}

	bgpRouterToData(d, &tmp_router)

	return diags
}

// bgpRouterToData stores the settings of a BGP router in the attributes.
func bgpRouterToData(d *schema.ResourceData, router *aoscxgo.BgpRouter) {
	d.Set("router_id", router.RouterID)
	if router.MaximumPaths != nil {
		d.Set("maximum_paths", *router.MaximumPaths)
	}
	if router.LogNeighborChanges != nil {
		d.Set("log_neighbor_changes", *router.LogNeighborChanges)
	}
	if router.FastExternalFallover != nil {
		d.Set("fast_external_fallover", *router.FastExternalFallover)
	}
	if router.DeterministicMed != nil {
		d.Set("deterministic_med", *router.DeterministicMed)
	}
	if router.AlwaysCompareMed != nil {
		d.Set("always_compare_med", *router.AlwaysCompareMed)
	}
	if router.KeepaliveTimer != nil {
		d.Set("keepalive_timer", *router.KeepaliveTimer)
	}
	if router.HoldtimeTimer != nil {
		d.Set("holdtime_timer", *router.HoldtimeTimer)
	}
	for prefix, family := range bgpFamilies {
		d.Set(prefix+"_networks", router.Networks[family])
		d.Set(prefix+"_redistribute", router.Redistribute[family])
	}
}

func resourceBgpRouterUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_router := bgpRouterFromData(d)

	if err := tmp_router.Update(sw); err != nil {
		diags = append(diags, diag.Errorf("Error in Updating BGP Router %s: %s", d.Id(), err)...)
		return diags
	}

	return resourceBgpRouterRead(ctx, d, m)
}

func resourceBgpRouterDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_router := aoscxgo.BgpRouter{
		Vrf: d.Get("vrf").(string),
		Asn: d.Get("asn").(int),
	}

	if err := tmp_router.Delete(sw); err != nil {
		diags = append(diags, diag.Errorf("Error in Deleting BGP Router %s: %s", d.Id(), err)...)
		return diags
	}

	d.SetId("")
	return nil
}
