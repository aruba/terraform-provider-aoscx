package aoscx

import (
	"fmt"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

const vrfEvpnFamily = "evpn"

// vrfFamily holds the route targets of an address family of a VRF.
type vrfFamily struct {
	imports []string
	exports []string
}

func vrfAddressFamilySchema() *schema.Schema {
	return &schema.Schema{
		Type:     schema.TypeSet,
		Optional: true,
		Description: "Route targets of an address family of the VRF. Address families that are not " +
			"listed are left unchanged on the switch; removing a block removes its route targets.",
		Elem: &schema.Resource{
			Schema: map[string]*schema.Schema{
				"address_family": &schema.Schema{
					Type:         schema.TypeString,
					Required:     true,
					ValidateFunc: validation.StringInSlice([]string{vrfEvpnFamily, "ipv4_unicast", "ipv6_unicast"}, false),
					Description:  "Address family to configure (evpn, ipv4_unicast or ipv6_unicast). Specify each family at most once.",
				},
				"import_route_targets": &schema.Schema{
					Type:        schema.TypeSet,
					Optional:    true,
					Elem:        &schema.Schema{Type: schema.TypeString},
					Description: "Route targets to import, for example 65000:1. EVPN also accepts auto. Route targets that are not listed are removed.",
				},
				"export_route_targets": &schema.Schema{
					Type:        schema.TypeSet,
					Optional:    true,
					Elem:        &schema.Schema{Type: schema.TypeString},
					Description: "Route targets to export, for example 65000:1. EVPN also accepts auto. Route targets that are not listed are removed.",
				},
			},
		},
	}
}

func stringSet(value interface{}) []string {
	list := []string{}
	if set, ok := value.(*schema.Set); ok {
		for _, item := range set.List() {
			list = append(list, item.(string))
		}
	}
	return list
}

// vrfFamilies converts the address_family blocks to a map by address family.
func vrfFamilies(value interface{}) (map[string]vrfFamily, error) {
	families := map[string]vrfFamily{}
	set, ok := value.(*schema.Set)
	if !ok {
		return families, nil
	}
	for _, item := range set.List() {
		block := item.(map[string]interface{})
		name := block["address_family"].(string)
		if _, duplicate := families[name]; duplicate {
			return nil, fmt.Errorf("address family %s is configured more than once", name)
		}
		families[name] = vrfFamily{
			imports: stringSet(block["import_route_targets"]),
			exports: stringSet(block["export_route_targets"]),
		}
	}
	return families, nil
}

// applyVrfFamilies makes the route targets of the VRF match the desired
// families. Families that were configured before and are not anymore are
// cleared.
func applyVrfFamilies(sw *aoscxgo.Client, name string, old, desired map[string]vrfFamily) error {
	for family, targets := range desired {
		if family == vrfEvpnFamily {
			vrf := aoscxgo.Vrf{Name: name, EvpnImportRouteTargets: targets.imports, EvpnExportRouteTargets: targets.exports}
			if err := vrf.Update(sw); err != nil {
				return fmt.Errorf("evpn route targets: %s", err)
			}
			continue
		}

		address_family := aoscxgo.VrfAddressFamily{Vrf: name, AddressFamily: family}
		exists := address_family.Get(sw) == nil
		address_family.ImportRouteTargets = targets.imports
		address_family.ExportRouteTargets = targets.exports

		var err error
		if exists {
			err = address_family.Update(sw)
		} else {
			err = address_family.Create(sw)
		}
		if err != nil {
			return fmt.Errorf("%s route targets: %s", family, err)
		}
	}

	for family := range old {
		if _, kept := desired[family]; kept {
			continue
		}
		if family == vrfEvpnFamily {
			vrf := aoscxgo.Vrf{Name: name, EvpnImportRouteTargets: []string{}, EvpnExportRouteTargets: []string{}}
			if err := vrf.Update(sw); err != nil {
				return fmt.Errorf("evpn route targets: %s", err)
			}
			continue
		}
		address_family := aoscxgo.VrfAddressFamily{Vrf: name, AddressFamily: family}
		if err := address_family.Delete(sw); err != nil {
			return fmt.Errorf("%s route targets: %s", family, err)
		}
	}

	return nil
}

// readVrfFamilies returns the route targets read from the switch for the
// address families that are managed in the configuration or state.
func readVrfFamilies(sw *aoscxgo.Client, vrf *aoscxgo.Vrf, managed map[string]vrfFamily) []interface{} {
	result := []interface{}{}
	for family := range managed {
		var targets vrfFamily
		if family == vrfEvpnFamily {
			targets = vrfFamily{imports: vrf.EvpnImportRouteTargets, exports: vrf.EvpnExportRouteTargets}
		} else {
			address_family := aoscxgo.VrfAddressFamily{Vrf: vrf.Name, AddressFamily: family}
			if err := address_family.Get(sw); err != nil {
				continue
			}
			targets = vrfFamily{imports: address_family.ImportRouteTargets, exports: address_family.ExportRouteTargets}
		}
		result = append(result, map[string]interface{}{
			"address_family":       family,
			"import_route_targets": stringsToInterfaces(targets.imports),
			"export_route_targets": stringsToInterfaces(targets.exports),
		})
	}
	return result
}

// vrfFamiliesWithTargets returns the address families of the VRF that have
// route targets.
func vrfFamiliesWithTargets(sw *aoscxgo.Client, vrf *aoscxgo.Vrf) []interface{} {
	all := map[string]vrfFamily{vrfEvpnFamily: {}, "ipv4_unicast": {}, "ipv6_unicast": {}}
	families := []interface{}{}
	for _, family := range readVrfFamilies(sw, vrf, all) {
		block := family.(map[string]interface{})
		if len(block["import_route_targets"].([]interface{}))+len(block["export_route_targets"].([]interface{})) > 0 {
			families = append(families, block)
		}
	}
	return families
}

func stringsToInterfaces(list []string) []interface{} {
	result := make([]interface{}, 0, len(list))
	for _, item := range list {
		result = append(result, item)
	}
	return result
}
