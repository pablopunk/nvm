package api

import (
	"strings"
	"testing"
)

func capabilityManifest(capabilities ...Capability) Manifest {
	return Manifest{APIVersion: "1.0", Identity: Identity{ID: "user.check", Title: "Check"}, Capabilities: capabilities}
}

// TestCapabilityNameWithACommaIsRejected: a comma-joined name could pass for system inside a saved review.
func TestCapabilityNameWithACommaIsRejected(t *testing.T) {
	err := capabilityManifest("foo,system").Validate()
	if err == nil || !strings.Contains(err.Error(), `"foo,system"`) {
		t.Fatalf("err = %v; want the comma-joined name refused", err)
	}
}

func TestCapabilityNamesOutsideTheCharsetAreRejected(t *testing.T) {
	for _, name := range []Capability{"", "Shell", "~v2", "shell ", "1shell", "shell:exec"} {
		if err := capabilityManifest(name).Validate(); err == nil {
			t.Errorf("%q was accepted", name)
		}
	}
}

func TestKnownAndUnknownWellFormedNamesAreAccepted(t *testing.T) {
	for _, capability := range append(KnownCapabilities(), "acme.future-thing") {
		if err := capabilityManifest(capability).Validate(); err != nil {
			t.Errorf("%q was refused: %v", capability, err)
		}
	}
}
