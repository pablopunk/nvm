package services

import (
	"fmt"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	appfeature "github.com/pablopunk/nvm/native/internal/features/apps"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/testpath"
)

// A Windows app is a shell:AppsFolder item. The listed item launches by its exact text; an item the host does not list
// and a relative file path are refused, and nothing launches for them.
func TestAppsLaunchAListedShellItemByItsExactTarget(t *testing.T) {
	host, deps := newDesktopHost(t)
	deps.OS = "windows"
	calculator := `shell:AppsFolder\Microsoft.WindowsCalculator_8wekyb3d8bbwe!App`
	host.shell.SetApps([]platform.App{{Name: "Calculator", ID: "Microsoft.WindowsCalculator", Path: calculator}}, nil)
	h := desktopHandler(t, deps, api.CapabilityDesktopApps)
	requireCode(t, serveRun(t, h, protocol.ServiceDesktopApps, protocol.OpLaunch, protocol.PathArgs{Path: `shell:AppsFolder\Evil!App`}), api.CodeInvalid, "shell item")
	requireCode(t, serveRun(t, h, protocol.ServiceDesktopApps, protocol.OpLaunch, protocol.PathArgs{Path: "calc.exe"}), api.CodeInvalid, "absolute")
	mustOK(t, serveRun(t, h, protocol.ServiceDesktopApps, protocol.OpLaunch, protocol.PathArgs{Path: calculator}))
	calls := host.shell.Calls()
	if len(calls) != 1 || calls[0].Arg != calculator {
		t.Fatalf("launch calls %+v; want only the listed shell item", calls)
	}
}

// Search filters every listed app before the listing limit, exact names first, so an app past the limit is found and
// a cut never drops an exact match. List stays one row per name, at most the limit.
func TestAppSearchFiltersTheWholeCatalogBeforeItsLimit(t *testing.T) {
	host, deps := newDesktopHost(t)
	var installed []platform.App
	for i := range maxListedApps + 100 {
		name := fmt.Sprintf("Tool %03d", i)
		installed = append(installed, platform.App{Name: name, Path: testpath.Abs("Applications", name+".app")})
	}
	installed = append(installed, platform.App{Name: "Tool", Path: testpath.Abs("Applications", "Tool.app")})
	host.shell.SetApps(installed, nil)
	h := desktopHandler(t, deps, api.CapabilityDesktopApps)
	var found []api.App
	if err := jsonInto(mustOK(t, serve(t, h, protocol.ServiceDesktopApps, protocol.OpSearch, protocol.QueryArgs{Query: "tool"})), &found); err != nil {
		t.Fatal(err)
	}
	if len(found) != maxListedApps || found[0].Name != "Tool" {
		t.Fatalf("search returned %d apps starting with %+v; want the exact Tool first, cut at %d", len(found), found[0], maxListedApps)
	}
	var listed []api.App
	if err := jsonInto(mustOK(t, serve(t, h, protocol.ServiceDesktopApps, protocol.OpList, nil)), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != maxListedApps {
		t.Fatalf("list returned %d apps; want %d", len(listed), maxListedApps)
	}
	mustOK(t, serveRun(t, h, protocol.ServiceDesktopApps, protocol.OpLaunch, protocol.PathArgs{Path: testpath.Abs("Applications", "Tool 599.app")}))
}

// Before the index has a usable listing, Running fails as unavailable rather than answering that nothing runs.
func TestRunningFailsWhileTheCatalogHasNoListing(t *testing.T) {
	port := &lifecycleRecorder{running: []appfeature.App{{Name: "Notes", Path: notesApp}}, catalogErr: appfeature.ErrCatalogLoading}
	h, _, _ := lifecycleTestHandler(t, port, platform.CapabilityAppRunning)
	requireCode(t, serve(t, h, protocol.ServiceDesktopApps, protocol.OpRunning, protocol.PathsArgs{Paths: []string{notesApp}}), api.CodeUnavailable, "still being listed")
	if len(port.asked) != 0 {
		t.Fatalf("asked about %v without a listing", port.asked)
	}
}
