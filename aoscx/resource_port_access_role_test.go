package aoscx

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestPortAccessRoleFromDataClearsUnsetAttributes(t *testing.T) {
	res := Provider().ResourcesMap["aoscx_port_access_role"]
	d := schema.TestResourceDataRaw(t, res.Schema, map[string]interface{}{
		"name":        "employee",
		"vlan_tag":    190,
		"vlan_trunks": []interface{}{192, 191},
	})

	role := portAccessRoleFromData(d)

	if role.Name != "employee" || role.Settings["vlan_tag"] != 190 {
		t.Errorf("unexpected role: %v", role)
	}
	if trunks := role.Settings["vlan_trunks"].([]int); len(trunks) != 2 || trunks[0] != 191 {
		t.Errorf("trunks must be sorted, got %v", trunks)
	}
	if value, found := role.Settings["mtu"]; !found || value != nil {
		t.Errorf("an unset attribute must be cleared, got %v", role.Settings["mtu"])
	}
	for _, key := range []string{"client_inactivity_timeout", "stp_admin_edge_port"} {
		if _, found := role.Settings[key]; found {
			t.Errorf("%s has a switch default and must only be sent when set", key)
		}
	}
}
