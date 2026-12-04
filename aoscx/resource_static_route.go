package aoscx

import (
	"context"
	"fmt"
	"strings"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceStaticRoute() *schema.Resource {
	return &schema.Resource{
		Description:   "Resource to configure static routes with one next hop on AOS-CX switches.",
		CreateContext: resourceStaticRouteCreate,
		ReadContext:   resourceStaticRouteRead,
		UpdateContext: resourceStaticRouteUpdate,
		DeleteContext: resourceStaticRouteDelete,
		Importer: &schema.ResourceImporter{
			StateContext: importStaticRoute,
		},
		Schema: map[string]*schema.Schema{
			"vrf": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				ForceNew:    true,
				Default:     "default",
				Description: "Name of the VRF of the static route. The VRF must already exist.",
			},
			"prefix": &schema.Schema{
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "IPv4 or IPv6 destination prefix in the address/mask format, for example 10.1.0.0/24.",
			},
			"type": &schema.Schema{
				Type:         schema.TypeString,
				Optional:     true,
				Default:      "forward",
				ValidateFunc: validation.StringInSlice([]string{"forward", "blackhole", "reject"}, false),
				Description:  "Type of the route. forward forwards the packets to the next hop, reject discards them and sends an ICMP unreachable message to the sender, blackhole silently discards them.",
			},
			"distance": &schema.Schema{
				Type:         schema.TypeInt,
				Optional:     true,
				Default:      1,
				ValidateFunc: validation.IntBetween(1, 255),
				Description:  "Administrative distance of the next hop.",
			},
			"next_hop_ip_address": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				Description: "IPv4 or IPv6 address of the next hop. A forward route needs a next hop IP address, a next hop interface, or both.",
			},
			"next_hop_interface": &schema.Schema{
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Interface through which the next hop can be reached, for example 1/1/2.",
			},
		},
	}
}

func staticRouteID(vrf, prefix string) string {
	return vrf + "/" + prefix
}

func staticRouteFromData(d *schema.ResourceData) aoscxgo.StaticRoute {
	return aoscxgo.StaticRoute{
		Vrf:              d.Get("vrf").(string),
		Prefix:           d.Get("prefix").(string),
		Type:             d.Get("type").(string),
		Distance:         d.Get("distance").(int),
		NextHopIP:        d.Get("next_hop_ip_address").(string),
		NextHopInterface: d.Get("next_hop_interface").(string),
	}
}

// importStaticRoute imports a static route identified by its VRF and prefix,
// for example default/10.1.0.0/24.
func importStaticRoute(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
	vrf, prefix, found := strings.Cut(d.Id(), "/")
	if !found || vrf == "" || prefix == "" {
		return nil, fmt.Errorf("invalid import ID %q: expected <vrf>/<prefix>, for example default/10.1.0.0/24", d.Id())
	}
	if err := d.Set("vrf", vrf); err != nil {
		return nil, err
	}
	if err := d.Set("prefix", prefix); err != nil {
		return nil, err
	}
	return []*schema.ResourceData{d}, nil
}

func resourceStaticRouteCreate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_route := staticRouteFromData(d)
	desired := tmp_route
	id := staticRouteID(tmp_route.Vrf, tmp_route.Prefix)

	err := tmp_route.Create(sw)

	if materialized := tmp_route.GetStatus(); !materialized {

		existing := aoscxgo.StaticRoute{Vrf: desired.Vrf, Prefix: desired.Prefix}
		if get_err := existing.Get(sw); get_err != nil {
			diags = append(diags, diag.Errorf("Error in Creating Static Route %s: %s", id, err)...)
			return diags
		}

		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "Static Route Already Existing",
			Detail:   id,
		})

		// The configured next hop replaces the existing one.
		if err = desired.Update(sw); err != nil {
			diags = append(diags, diag.Errorf("Error in Updating Static Route %s: %s", id, err)...)
			return diags
		}
	}

	d.SetId(id)

	return append(diags, resourceStaticRouteRead(ctx, d, m)...)
}

func resourceStaticRouteRead(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_route := aoscxgo.StaticRoute{
		Vrf:    d.Get("vrf").(string),
		Prefix: d.Get("prefix").(string),
	}

	if err := tmp_route.Get(sw); err != nil {
		// Failure in static route retrieval
		d.SetId("")
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  "Static Route Not Found",
			Detail:   "Static Route Not Found",
		})
		return diags
	}

	d.Set("vrf", tmp_route.Vrf)
	d.Set("prefix", tmp_route.Prefix)
	d.Set("type", tmp_route.Type)
	d.Set("distance", tmp_route.Distance)
	d.Set("next_hop_ip_address", tmp_route.NextHopIP)
	d.Set("next_hop_interface", tmp_route.NextHopInterface)

	return diags
}

func resourceStaticRouteUpdate(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_route := staticRouteFromData(d)

	if err := tmp_route.Update(sw); err != nil {
		diags = append(diags, diag.Errorf("Error in Updating Static Route %s: %s", d.Id(), err)...)
		return diags
	}

	return resourceStaticRouteRead(ctx, d, m)
}

func resourceStaticRouteDelete(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics

	sw := m.(*aoscxgo.Client)

	tmp_route := aoscxgo.StaticRoute{
		Vrf:    d.Get("vrf").(string),
		Prefix: d.Get("prefix").(string),
	}

	if err := tmp_route.Delete(sw); err != nil {
		diags = append(diags, diag.Errorf("Error in Deleting Static Route %s: %s", d.Id(), err)...)
		return diags
	}

	d.SetId("")
	return nil
}
