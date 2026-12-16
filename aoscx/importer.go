package aoscx

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// importByName imports a resource identified by a string key, such as an
// interface name (e.g. "1/1/1"). The ID is copied into the given attribute so
// that Read can fetch the object.
func importByName(attribute string) *schema.ResourceImporter {
	return &schema.ResourceImporter{
		StateContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
			if d.Id() == "" {
				return nil, fmt.Errorf("an import ID is required")
			}
			if err := d.Set(attribute, d.Id()); err != nil {
				return nil, err
			}
			return []*schema.ResourceData{d}, nil
		},
	}
}

// importByVlanID imports a resource identified by a VLAN id. The ID may be
// given as "100" or, for VLAN interfaces, as "vlanint_100".
func importByVlanID(idPrefix string) *schema.ResourceImporter {
	return &schema.ResourceImporter{
		StateContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
			raw := strings.TrimPrefix(d.Id(), idPrefix)
			vlanID, err := strconv.Atoi(raw)
			if err != nil || vlanID < 1 || vlanID > 4094 {
				return nil, fmt.Errorf("invalid import ID %q: expected a VLAN id between 1 and 4094", d.Id())
			}
			d.SetId(idPrefix + raw)
			if err := d.Set("vlan_id", vlanID); err != nil {
				return nil, err
			}
			return []*schema.ResourceData{d}, nil
		},
	}
}
