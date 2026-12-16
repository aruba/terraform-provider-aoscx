package aoscx

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func TestSettingsFromDataSendsOnlyConfiguredServerAttributes(t *testing.T) {
	r := resourceRadiusServer()
	d := schema.TestResourceDataRaw(t, r.Schema, map[string]interface{}{
		"address":      "192.0.2.10",
		"passkey":      "secret",
		"timeout":      5,
		"server_group": map[string]interface{}{"corp": 2},
	})

	settings := settingsFromData(d, radiusServerSchemaAttributes)

	if settings["passkey"] != "secret" || settings["timeout"] != 5 {
		t.Errorf("unexpected settings %v", settings)
	}
	if groups := settings["server_group"].(map[string]int); groups["corp"] != 2 {
		t.Errorf("unexpected groups %v", groups)
	}
	if _, found := settings["retries"]; found {
		t.Errorf("an attribute the switch gives a default must not be sent when not set, got %v", settings)
	}
}

func TestSettingsFromDataDoesNotClearUnsetPasskey(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceRadiusServer().Schema, map[string]interface{}{"address": "192.0.2.10"})
	if _, found := settingsFromData(d, radiusServerSchemaAttributes)["passkey"]; found {
		t.Errorf("the passkey must not be sent when not set")
	}
}

func TestServerGroupPrioClearsUnsetLists(t *testing.T) {
	d := schema.TestResourceDataRaw(t, resourceAaaServerGroupPrio().Schema, map[string]interface{}{
		"session_type":               "ssh",
		"authentication_group_prios": []interface{}{"tac", "local"},
	})
	settings := settingsFromData(d, aaaServerGroupPrioSchemaAttributes)
	if auth := settings["authentication_group_prios"].([]string); len(auth) != 2 || auth[0] != "tac" {
		t.Errorf("the order must be kept, got %v", auth)
	}
	if accounting := settings["accounting_group_prios"].([]string); len(accounting) != 0 {
		t.Errorf("an unset list must be cleared, got %v", accounting)
	}
}

func TestAaaServerGroupHasNoUpdate(t *testing.T) {
	if err := resourceAaaServerGroup().InternalValidate(nil, true); err != nil {
		t.Errorf("invalid resource: %v", err)
	}
}
