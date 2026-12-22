package app

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

const startupLibrariesProbe = "NVM_TEST_STARTUP_LIBRARIES"

// TestStartingThePackageLoadsNoWebKit guards the palette's layer-shell panel: gtk4-layer-shell only works when it is
// loaded before libwayland-client, which WebKitGTK brings in. A package variable that loads WebKitGTK runs before
// MyGo can load anything, so the palette would open as a framed window. A fresh process is needed because other tests
// here load it on purpose.
func TestStartingThePackageLoadsNoWebKit(t *testing.T) {
	if os.Getenv(startupLibrariesProbe) != "" {
		maps, err := os.ReadFile("/proc/self/maps")
		if err != nil {
			t.Fatal(err)
		}
		for _, library := range []string{"libwebkitgtk", "libwayland-client"} {
			if strings.Contains(string(maps), library) {
				t.Errorf("%s is loaded before the app starts", library)
			}
		}
		return
	}
	probe := exec.Command(os.Args[0], "-test.run=^TestStartingThePackageLoadsNoWebKit$")
	probe.Env = append(os.Environ(), startupLibrariesProbe+"=1")
	if out, err := probe.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
