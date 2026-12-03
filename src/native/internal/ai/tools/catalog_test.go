package tools

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/services"
	appfeature "github.com/pablopunk/nvm/native/internal/features/apps"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/platform/testpath"
)

// catalogRig is the app tools over the production app catalog, as the app wires them: the apps services' index,
// scanned from the shell, behind the extension services under the tools' manifest.
type catalogRig struct {
	set   Set
	shell *fake.Shell
}

// newCatalogRig scans installed on goos into the index when scanned is set; otherwise the index has no listing yet.
func newCatalogRig(t *testing.T, goos string, installed []platform.App, scanned bool) catalogRig {
	t.Helper()
	ports := fake.NewSet()
	ports.Shell.SetApps(installed, nil)
	catalog := appfeature.NewServices(appfeature.ServicesOptions{Ports: ports.Ports(), Platform: goos, Home: home})
	if scanned {
		if err := catalog.Index.Scan(); err != nil {
			t.Fatal(err)
		}
	}
	host := services.New(services.Deps{Clock: ports.Clock, Shell: ports.Shell, Apps: catalog, OS: goos}, HostManifest())
	t.Cleanup(func() { _ = host.Close() })
	return catalogRig{set: appToolsOver(t, host), shell: ports.Shell}
}

// prepareOpen is what open_app resolves name to before the user is asked.
func (c catalogRig) prepareOpen(t *testing.T, name string) (string, func() error, error) {
	t.Helper()
	tool, _ := c.set.Tools.Lookup("open_app")
	prepared, err := tool.Prepare(context.Background(), []byte(fmt.Sprintf(`{"name":%q}`, name)))
	if err != nil {
		return "", nil, err
	}
	return prepared.Input, func() error { _, err := prepared.Run(context.Background(), nil); return err }, nil
}

// Two installs of one name stay two apps in the catalog, so open_app asks for the exact one before the user is asked
// rather than opening whichever install the palette row kept, and list_apps says where each one is.
func TestTwoInstallsOfANameAreAmbiguousInTheProductionCatalog(t *testing.T) {
	system, user := testpath.Abs("Applications", "Notes.app"), testpath.Abs("Users", "u", "Applications", "Notes.app")
	rig := newCatalogRig(t, "darwin", []platform.App{{Name: "Notes", Path: system}, {Name: "Notes", Path: user}}, true)
	if _, _, err := rig.prepareOpen(t, "Notes"); err == nil || !strings.Contains(err.Error(), "more than one") {
		t.Fatalf("open_app Notes = %v; want ambiguity before the question", err)
	}
	listing, err := runTool(t, rig.set, "list_apps", `{"query":"notes"}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(listing, agent.VisiblePayload(system)) || !strings.Contains(listing, agent.VisiblePayload(user)) {
		t.Fatalf("listing %q does not say where each Notes is", listing)
	}
}

// An app past the first listing limit is still found and opened: the catalog is filtered before it is cut. A second
// match past the limit still makes a name ambiguous.
func TestAppsPastTheListingLimitAreFoundAndOpened(t *testing.T) {
	var installed []platform.App
	for i := range 600 {
		name := fmt.Sprintf("App %03d", i)
		installed = append(installed, platform.App{Name: name, Path: testpath.Abs("Applications", name+".app")})
	}
	zebra := testpath.Abs("Applications", "Zebra.app")
	installed = append(installed,
		platform.App{Name: "Zebra", Path: zebra},
		platform.App{Name: "Zeta Notes", Path: testpath.Abs("Applications", "Zeta Notes.app")},
		platform.App{Name: "Zeta Notes Pro", Path: testpath.Abs("Applications", "Zeta Notes Pro.app")})
	rig := newCatalogRig(t, "darwin", installed, true)
	_, run, err := rig.prepareOpen(t, "zebra")
	if err != nil {
		t.Fatalf("open_app zebra: %v", err)
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if launched := launchedPaths(rig.shell); len(launched) != 1 || launched[0] != zebra {
		t.Fatalf("launched %q; want %s", launched, zebra)
	}
	if _, _, err := rig.prepareOpen(t, "zeta"); err == nil || !strings.Contains(err.Error(), "more than one") {
		t.Fatalf("open_app zeta = %v; want ambiguity", err)
	}
}

// A Windows app is a shell:AppsFolder item, not a file path: the one the catalog lists is approved and opened by its
// exact target through the shared launch operation.
func TestAWindowsShellItemOpensThroughTheSharedLaunch(t *testing.T) {
	calculator := `shell:AppsFolder\Microsoft.WindowsCalculator_8wekyb3d8bbwe!App`
	rig := newCatalogRig(t, "windows", []platform.App{{Name: "Calculator", ID: "Microsoft.WindowsCalculator", Path: calculator}}, true)
	question, run, err := rig.prepareOpen(t, "calculator")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(question, "Calculator") {
		t.Fatalf("question %q does not name the app", question)
	}
	if err := run(); err != nil {
		t.Fatalf("launching the listed shell item: %v", err)
	}
	if launched := launchedPaths(rig.shell); len(launched) != 1 || launched[0] != calculator {
		t.Fatalf("launched %q; want the listed shell item", launched)
	}
}

// Before the catalog has a listing, the tools say it is still loading instead of "no app matches".
func TestAColdCatalogIsNotAnEmptyOne(t *testing.T) {
	rig := newCatalogRig(t, "darwin", []platform.App{{Name: "Notes", Path: testpath.Abs("Applications", "Notes.app")}}, false)
	if _, err := runTool(t, rig.set, "list_apps", `{}`); err == nil || !strings.Contains(err.Error(), "still being listed") {
		t.Fatalf("list_apps on a cold catalog = %v; want a retryable loading failure", err)
	}
	if _, _, err := rig.prepareOpen(t, "Notes"); err == nil || !strings.Contains(err.Error(), "still being listed") {
		t.Fatalf("open_app on a cold catalog = %v", err)
	}
}
