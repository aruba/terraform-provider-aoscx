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
	"golang.org/x/exp/slices"
)

var bgpNeighborFamilies = []string{"ipv4-unicast", "ipv6-unicast", "l2vpn-evpn"}

func resourceBgpNeighbor() *schema.Resource {
	return &schema.Resource{
		Description:   "Resource to configure a BGP neighbor on AOS-CX switches. The BGP router must already exist.",
		CreateContext: resourceBgpNeighborCreate,
		ReadContext:   resourceBgpNeighborRead,
		UpdateContext: resourceBgpNeighborUpdate,
		DeleteContext: resourceBgpNeighborDelete,
		Importer: &schema.ResourceImporter{
			StateContext: importBgpNeighbor,
		},
		Schema: map[string]*schema.Schema{
			"vrf": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				ForceNew:    true,
				Default:     "default",
				Description: "Name of the VRF of the BGP router.",
			},
			"asn": &schema.Schema{
				Type:         schema.TypeInt,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validation.IntBetween(1, 4294967295),
				Description:  "AS number of the BGP router of the neighbor.",
			},
			"address": &schema.Schema{
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "IPv4 or IPv6 address of the neighbor.",
			},
			"remote_as": &schema.Schema{
				Type:         schema.TypeInt,
				Required:     true,
				ValidateFunc: validation.IntBetween(1, 4294967295),
				Description:  "AS number of the neighbor.",
			},
			"description": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "",
				Description: "Description of the neighbor.",
			},
			"update_source": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				Default:     "",
				Description: "Name of the interface used as source of the session, for example loopback0. Empty uses the interface of the outgoing route.",
			},
			"ebgp_multihop": &schema.Schema{
				Type:         schema.TypeInt,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.IntBetween(1, 255),
				Description:  "Maximum number of hops to an eBGP neighbor. The default is 1.",
			},
			"shutdown": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Administratively shut the neighbor down.",
			},
			"passive": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Do not initiate the session, only accept it.",
			},
			"remove_private_as": &schema.Schema{
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Remove the private AS numbers from the paths sent to the neighbor.",
			},
			"weight": &schema.Schema{
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      0,
				ValidateFunc: validation.IntBetween(0, 65535),
				Description:  "Default weight of the routes received from the neighbor.",
			},
			"keepalive_timer": &schema.Schema{
				Type:         schema.TypeInt,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.IntBetween(0, 65535),
				Description:  "Keepalive interval of the session, in seconds. The default is 60.",
			},
			"holdtime_timer": &schema.Schema{
				Type:         schema.TypeInt,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.IntBetween(0, 65535),
				Description:  "Hold time of the session, in seconds. The default is 180.",
			},
			"connect_retry_timer": &schema.Schema{
				Type:         schema.TypeInt,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.IntBetween(1, 65535),
				Description:  "Connect retry interval of the session, in seconds. The default is 120.",
			},
			"activate_address_families": &schema.Schema{
				Type:     schema.TypeSet,
				Optional: true,
				Elem: &schema.Schema{
					Type:         schema.TypeString,
					ValidateFunc: validation.StringInSlice(bgpNeighborFamilies, false),
				},
				Description: "Address families in which the neighbor is activated: ipv4-unicast, ipv6-unicast or l2vpn-evpn. The other families are deactivated.",
			},
			"send_community": &schema.Schema{
				Type:     schema.TypeMap,
				Optional: true,
				Elem:     &schema.Schema{Type: schema.TypeString},
				Description: "Communities sent to the neighbor, per address family (ipv4-unicast, ipv6-unicast or l2vpn-evpn): both, extended or standard. " +
					"The families that are not listed send no community.",
				ValidateFunc: validateBgpSendCommunity,
			},
			"route_reflector_client_address_families": &schema.Schema{
				Type:     schema.TypeSet,
				Optional: true,
				Elem: &schema.Schema{
					Type:         schema.TypeString,
					ValidateFunc: validation.StringInSlice(bgpNeighborFamilies, false),
				},
				Description: "Address families in which the neighbor is a route reflector client: ipv4-unicast, ipv6-unicast or l2vpn-evpn. The other families are not reflected.",
			},
			"password": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				Sensitive:   true,
				Description: "Password of the session. The switch does not return it, so it is not read back and a change made outside Terraform is not detected. Removing it from the configuration does not remove it from the switch.",
			},
		},
	}
}

// validateBgpSendCommunity checks the address families and the communities of
// the send_community attribute.
func validateBgpSendCommunity(i interface{}, k string) ([]string, []error) {
	var errs []error
	for family, value := range i.(map[string]interface{}) {
		if !slices.Contains(bgpNeighborFamilies, family) {
			errs = append(errs, fmt.Errorf("%s: unknown address family %q, expected one of %v", k, family, bgpNeighborFamilies))
		}
		if text, _ := value.(string); text != "both" && text != "extended" && text != "standard" {
			errs = append(errs, fmt.Errorf("%s: the communities of %s must be both, extended or standard, got %v", k, family, value))
		}
	}
	return nil, errs
}

func bgpNeighborID(vrf string, asn int, address string) string {
	return vrf + "/" + strconv.Itoa(asn) + "/" + address
}

func bgpNeighborFromData(d *schema.ResourceData) aoscxgo.BgpNeighbor {
	description := d.Get("description").(string)
	source := d.Get("update_source").(string)
	hops := d.Get("ebgp_multihop").(int)
	shutdown := d.Get("shutdown").(bool)
	passive := d.Get("passive").(bool)
	removePrivateAs := d.Get("remove_private_as").(bool)
	weight := d.Get("weight").(int)
	keepalive := d.Get("keepalive_timer").(int)
	holdtime := d.Get("holdtime_timer").(int)
	connectRetry := d.Get("connect_retry_timer").(int)

	neighbor := aoscxgo.BgpNeighbor{
		Vrf:             d.Get("vrf").(string),
		Asn:             d.Get("asn").(int),
		Address:         d.Get("address").(string),
		RemoteAs:        d.Get("remote_as").(int),
		Description:     &description,
		UpdateSource:    &source,
		Shutdown:        &shutdown,
		Passive:         &passive,
		RemovePrivateAs: &removePrivateAs,
		Weight:          &weight,
		Password:        d.Get("password").(string),
		Activate:        map[string]bool{},
	}
	// The switch decides the values that are not configured.
	if hops != 0 {
		neighbor.EbgpMultihop = &hops
	}
	if keepalive != 0 {
		neighbor.KeepaliveTimer = &keepalive
	}
	if holdtime != 0 {
		neighbor.HoldtimeTimer = &holdtime
	}
	if connectRetry != 0 {
		neighbor.ConnectRetryTimer = &connectRetry
	}

	active := d.Get("activate_address_families").(*schema.Set)
	for _, family := range bgpNeighborFamilies {
		neighbor.Activate[family] = active.Contains(family)
	}

	communities := d.Get("send_community").(map[string]interface{})
	reflected := d.Get("route_reflector_client_address_families").(*schema.Set)
	neighbor.SendCommunity = map[string]string{}
	neighbor.RouteReflectorClient = map[string]bool{}
	for _, family := range bgpNeighborFamilies {
		neighbor.SendCommunity[family] = "none"
		if value, ok := communities[family].(string); ok {
			neighbor.SendCommunity[family] = value
		}
		neighbor.RouteReflectorClient[family] = reflected.Contains(family)
	}
	return neighbor
}

// importBgpNeighbor imports a BGP neighbor identified by its VRF, the AS number
// of its router and its address, for example default/65001/10.0.0.1.
func importBgpNeighbor(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	parts := strings.SplitN(d.Id(), "/", 3)
	var asn int
	var err error
	if len(parts) == 3 {
		asn, err = strconv.Atoi(parts[1])
	}
	if len(parts) != 3 || parts[0] == "" || parts[2] == "" || err != nil {
		return nil, fmt.Errorf("invalid import ID %q: expected <vrf>/<asn>/<address>, for example default/65001/10.0.0.1", d.Id())
	}
	if err := d.Set("vrf", parts[0]); err != nil {
		return nil, err
	}
	if err := d.Set("asn", asn); err != nil {
		return nil, err
	}
	if err := d.Set("address", parts[2]); err != nil {
		return nil, err
	}
	return []*schema.ResourceData{d}, nil
}

func resourceBgpNeighborCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_neighbor := bgpNeighborFromData(d)
	desired := tmp_neighbor
	id := bgpNeighborID(tmp_neighbor.Vrf, tmp_neighbor.Asn, tmp_neighbor.Address)

	err := tmp_neighbor.Create(sw)

	if materialized := tmp_neighbor.GetStatus(); !materialized {

		existing := aoscxgo.BgpNeighbor{Vrf: desired.Vrf, Asn: desired.Asn, Address: desired.Address}
		if get_err := existing.Get(sw); get_err != nil {
			diags = append(diags, diag.Errorf("Error in Creating BGP Neighbor %s: %s", id, err)...)
			return diags
		}

		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "BGP Neighbor Already Existing",
			Detail:   id,
		})

		if err = desired.Update(sw); err != nil {
			diags = append(diags, diag.Errorf("Error in Updating BGP Neighbor %s: %s", id, err)...)
			return diags
		}
	}

	d.SetId(id)

	return append(diags, resourceBgpNeighborRead(ctx, d, m)...)
}

func resourceBgpNeighborRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_neighbor := aoscxgo.BgpNeighbor{
		Vrf:     d.Get("vrf").(string),
		Asn:     d.Get("asn").(int),
		Address: d.Get("address").(string),
	}

	if err := tmp_neighbor.Get(sw); err != nil {
		// Failure in BGP neighbor retrieval
		d.SetId("")
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "BGP Neighbor Not Found",
			Detail:   "BGP Neighbor Not Found",
		})
		return diags
	}

	bgpNeighborToData(d, &tmp_neighbor)

	return diags
}

// bgpNeighborToData stores the settings of a BGP neighbor in the attributes.
func bgpNeighborToData(d *schema.ResourceData, neighbor *aoscxgo.BgpNeighbor) {
	d.Set("remote_as", neighbor.RemoteAs)
	if neighbor.Description != nil {
		d.Set("description", *neighbor.Description)
	}
	if neighbor.UpdateSource != nil {
		d.Set("update_source", *neighbor.UpdateSource)
	}
	if neighbor.EbgpMultihop != nil {
		d.Set("ebgp_multihop", *neighbor.EbgpMultihop)
	}
	if neighbor.Shutdown != nil {
		d.Set("shutdown", *neighbor.Shutdown)
	}
	if neighbor.Passive != nil {
		d.Set("passive", *neighbor.Passive)
	}
	if neighbor.RemovePrivateAs != nil {
		d.Set("remove_private_as", *neighbor.RemovePrivateAs)
	}
	if neighbor.Weight != nil {
		d.Set("weight", *neighbor.Weight)
	}
	if neighbor.KeepaliveTimer != nil {
		d.Set("keepalive_timer", *neighbor.KeepaliveTimer)
	}
	if neighbor.HoldtimeTimer != nil {
		d.Set("holdtime_timer", *neighbor.HoldtimeTimer)
	}
	if neighbor.ConnectRetryTimer != nil {
		d.Set("connect_retry_timer", *neighbor.ConnectRetryTimer)
	}

	active := []string{}
	for _, family := range bgpNeighborFamilies {
		if neighbor.Activate[family] {
			active = append(active, family)
		}
	}
	d.Set("activate_address_families", active)

	communities := map[string]interface{}{}
	reflected := []string{}
	for _, family := range bgpNeighborFamilies {
		if value := neighbor.SendCommunity[family]; value != "" && value != "none" {
			communities[family] = value
		}
		if neighbor.RouteReflectorClient[family] {
			reflected = append(reflected, family)
		}
	}
	d.Set("send_community", communities)
	d.Set("route_reflector_client_address_families", reflected)
}

func resourceBgpNeighborUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_neighbor := bgpNeighborFromData(d)

	if err := tmp_neighbor.Update(sw); err != nil {
		diags = append(diags, diag.Errorf("Error in Updating BGP Neighbor %s: %s", d.Id(), err)...)
		return diags
	}

	return resourceBgpNeighborRead(ctx, d, m)
}

func resourceBgpNeighborDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_neighbor := aoscxgo.BgpNeighbor{
		Vrf:     d.Get("vrf").(string),
		Asn:     d.Get("asn").(int),
		Address: d.Get("address").(string),
	}

	if err := tmp_neighbor.Delete(sw); err != nil {
		diags = append(diags, diag.Errorf("Error in Deleting BGP Neighbor %s: %s", d.Id(), err)...)
		return diags
	}

	d.SetId("")
	return nil
}
