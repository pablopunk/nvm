package apps

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

const notesID = "com.apple.Notes"

var notesApp = App{ID: notesID, Name: "Notes", Path: notesBundle}

// toggleServices is the apps services on macOS with a scripted desktop: the capabilities, a window world, a shell and
// a helper that answers the hide script.
func toggleServices(caps ...platform.Capability) (*Services, *fake.WindowManager, *fake.Shell, *fake.Helper) {
	windows, shell, helper := fake.NewWindowManager(), fake.NewShell(), fake.NewHelper()
	helper.Script(osascriptBinary, fake.HelperScript{})
	ports := platform.Ports{Windows: windows, Shell: shell, Helper: helper, Capabilities: platform.NewCapabilities(caps...)}
	return &Services{ports: ports, platform: "darwin"}, windows, shell, helper
}

var macToggleCaps = []platform.Capability{platform.CapabilityFrontmostApp, platform.CapabilityAppHide}

func TestShortcutHidesTheAppThatIsInFront(t *testing.T) {
	svc, windows, shell, helper := toggleServices(macToggleCaps...)
	windows.Focus(windows.AddWindow(fake.SimWindow{PID: 7, BundleID: notesID, AppName: "Notes"}))
	if err := svc.ShowOrHide(notesApp); err != nil {
		t.Fatal(err)
	}
	if len(helper.Calls()) != 1 || len(shell.Calls()) != 0 {
		t.Fatalf("hid %d times and launched %d times; want one hide and no launch", len(helper.Calls()), len(shell.Calls()))
	}
}

func TestShortcutLaunchesTheAppWhenAnotherIsInFront(t *testing.T) {
	svc, windows, shell, helper := toggleServices(macToggleCaps...)
	windows.Focus(windows.AddWindow(fake.SimWindow{PID: 9, BundleID: "com.apple.mail", AppName: "Mail"}))
	if err := svc.ShowOrHide(notesApp); err != nil {
		t.Fatal(err)
	}
	if len(helper.Calls()) != 0 || len(shell.Calls()) != 1 {
		t.Fatalf("hid %d times and launched %d times; want one launch", len(helper.Calls()), len(shell.Calls()))
	}
}

func TestShortcutOnlyLaunchesWithoutTheHideCapability(t *testing.T) {
	svc, windows, shell, helper := toggleServices(platform.CapabilityFrontmostApp)
	windows.Focus(windows.AddWindow(fake.SimWindow{PID: 7, BundleID: notesID, AppName: "Notes"}))
	if err := svc.ShowOrHide(notesApp); err != nil {
		t.Fatal(err)
	}
	if svc.CanHideFrontmost() || len(helper.Calls()) != 0 || len(shell.Calls()) != 1 {
		t.Fatalf("an app that is in front was hidden without the capability; launches %d", len(shell.Calls()))
	}
}

func TestShortcutLaunchesWhenNoAppIsInFront(t *testing.T) {
	svc, _, shell, _ := toggleServices(macToggleCaps...)
	if err := svc.ShowOrHide(notesApp); err != nil {
		t.Fatal(err)
	}
	if len(shell.Calls()) != 1 {
		t.Fatalf("launches = %d, want 1", len(shell.Calls()))
	}
}
