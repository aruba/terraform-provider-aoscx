package aoscx

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

func importWith(t *testing.T, r *schema.Resource, id string) (*schema.ResourceData, error) {
	t.Helper()
	d := r.TestResourceData()
	d.SetId(id)
	out, err := r.Importer.StateContext(context.Background(), d, nil)
	if err != nil {
		return nil, err
	}
	return out[0], nil
}

func TestImportIDs(t *testing.T) {
	d, err := importWith(t, resourceVlan(), "100")
	if err != nil || d.Get("vlan_id") != 100 || d.Id() != "100" {
		t.Fatalf("vlan: id=%q vlan_id=%v err=%v", d.Id(), d.Get("vlan_id"), err)
	}

	for _, id := range []string{"100", "vlanint_100"} {
		d, err = importWith(t, resourceVlanInterface(), id)
		if err != nil || d.Get("vlan_id") != 100 || d.Id() != "vlanint_100" {
			t.Fatalf("vlan_interface %q: id=%q vlan_id=%v err=%v", id, d.Id(), d.Get("vlan_id"), err)
		}
	}

	for attr, r := range map[string]*schema.Resource{
		"name":      resourceInterface(),
		"interface": resourceL2Interface(),
	} {
		d, err = importWith(t, r, "1/1/1")
		if err != nil || d.Get(attr) != "1/1/1" {
			t.Fatalf("%s: got %v err=%v", attr, d.Get(attr), err)
		}
	}
	if _, err = importWith(t, resourceL3Interface(), "1/1/2"); err != nil {
		t.Fatalf("l3_interface: %v", err)
	}
}

func TestImportRejectsInvalidIDs(t *testing.T) {
	for _, id := range []string{"abc", "0", "4095", "vlanint_x"} {
		if _, err := importWith(t, resourceVlanInterface(), id); err == nil {
			t.Errorf("vlan_interface: %q should be rejected", id)
		}
	}
	if _, err := importWith(t, resourceVlan(), "1/1/1"); err == nil {
		t.Error("vlan: a non numeric ID should be rejected")
	}
}
