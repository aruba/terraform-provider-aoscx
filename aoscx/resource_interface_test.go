package aoscx

import (
	"testing"
)

func TestResourceInterfaceMtuIsOptionalAndValidated(t *testing.T) {
	mtu := resourceInterface().Schema["mtu"]

	if !mtu.Optional || !mtu.Computed {
		t.Fatal("mtu must be optional and computed so an unset value keeps the switch configuration")
	}
	if _, errs := mtu.ValidateFunc(0, "mtu"); len(errs) == 0 {
		t.Fatal("an MTU of 0 must be rejected")
	}
	if _, errs := mtu.ValidateFunc(9198, "mtu"); len(errs) != 0 {
		t.Fatalf("unexpected error: %v", errs)
	}
}
