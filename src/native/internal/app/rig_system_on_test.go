//go:build automation

package app

import (
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// The rig's recorder answers for every system intent the app knows, so the palette offers the commands on any image.
func TestRigPortsReportEverySystemCapabilityItRecords(t *testing.T) {
	ports := rigPorts(fake.NewSet().Ports())
	for _, capability := range platform.AllCapabilities() {
		if strings.HasPrefix(string(capability), "system.") && !ports.Capabilities.Supported(capability) {
			t.Errorf("the rig records %s but does not report it", capability)
		}
	}
}

// The rig's URL opener follows an address on this computer like a browser and only records any other.
func TestRigShellFollowsOnlyLocalAddresses(t *testing.T) {
	ports := rigPorts(fake.NewSet().Ports())
	if err := ports.Shell.OpenURL("https://example.com/authorize?state=s"); err != nil {
		t.Fatalf("a remote address = %v; want it only recorded", err)
	}
	if err := ports.Shell.OpenURL("http://127.0.0.1:1/authorize"); err == nil {
		t.Fatal("a local address was not fetched")
	}
}
