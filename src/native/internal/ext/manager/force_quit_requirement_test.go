package manager

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/apps"
	"github.com/pablopunk/nvm/native/internal/ext/services"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// TestForceQuitAppsIsListedOnlyWhereForceQuitIsOffered: the command requires the force quit capability, so a system
// without it, such as Linux, never lists it.
func TestForceQuitAppsIsListedOnlyWhereForceQuitIsOffered(t *testing.T) {
	commands, err := apps.New().Commands(nil)
	if err != nil {
		t.Fatal(err)
	}
	var required []api.Operation
	for _, command := range commands {
		if command.ID == apps.ForceQuitCommandID {
			required = command.Requires
		}
	}
	mac := &Manager{serviceDeps: services.Deps{Capabilities: platform.NewCapabilities(platform.CapabilityAppForceQuit)}}
	linux := &Manager{serviceDeps: services.Deps{Capabilities: platform.NewCapabilities(platform.CapabilityAppQuit)}}
	if len(required) == 0 || !mac.OperationsSupported(required) || linux.OperationsSupported(required) {
		t.Fatalf("Force Quit Apps requires %v; want it offered with the capability and refused without", required)
	}
}
