package grants

import (
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func TestSystemGrantsItselfAndTheIntentsItStandsFor(t *testing.T) {
	granted := Granted([]api.Capability{api.CapabilitySystem})
	for _, want := range []api.Capability{api.CapabilitySystem, api.CapabilityShell, api.CapabilityNotify, api.CapabilityAppsControl} {
		if !granted[want] {
			t.Errorf("system does not grant %s", want)
		}
	}
	if len(granted) != 4 {
		t.Fatalf("system grants %v; want exactly itself, shell, notify and apps.control", granted)
	}
}

func TestNarrowCapabilitiesGrantOnlyThemselves(t *testing.T) {
	for _, narrow := range []api.Capability{api.CapabilityShell, api.CapabilityNotify, api.CapabilityAppsControl} {
		if grants := Of(narrow); len(grants) != 1 || grants[0] != narrow {
			t.Errorf("%s grants %v; want only itself", narrow, grants)
		}
	}
}

func TestIntentCapabilitiesAreKnown(t *testing.T) {
	known := api.KnownCapabilities()
	for _, capability := range []api.Capability{api.CapabilitySystem, api.CapabilityShell, api.CapabilityNotify, api.CapabilityAppsControl} {
		if !slices.Contains(known, capability) {
			t.Errorf("%s is not a known capability", capability)
		}
	}
	manifest := api.Manifest{Capabilities: []api.Capability{api.CapabilityShell, api.CapabilityNotify, api.CapabilityAppsControl}}
	if unknown := manifest.UnknownCapabilities(); len(unknown) != 0 {
		t.Fatalf("unknown = %v; want the intent names accepted", unknown)
	}
}
