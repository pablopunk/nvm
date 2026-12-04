package codemode

import (
	"context"
	"sync"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/effects"
	"github.com/pablopunk/nvm/native/internal/ext/services"
	appfeature "github.com/pablopunk/nvm/native/internal/features/apps"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// Installed apps of the desktop fixture.
const (
	musicPath  = "/Applications/Music.app"
	safariPath = "/Applications/Safari.app"
)

// fakeApps is the host's app lifecycle over two installed apps. It records every effect; onInstances runs before each
// read of an app's processes, so a test can change them between the question and the effect.
type fakeApps struct {
	mu          sync.Mutex
	processes   map[string][]appfeature.Instance
	quit        []string
	hidden      []string
	forced      [][]appfeature.Instance
	reads       int
	onInstances func(reads int)
	// forceOutcome, when set, is what the helper reports for a force quit, such as processes that ended on their own.
	forceOutcome *appfeature.QuitOutcome
}

func newFakeApps() *fakeApps {
	return &fakeApps{processes: map[string][]appfeature.Instance{
		musicPath: {
			{PID: 401, Executable: musicPath + "/Contents/MacOS/Music", Started: "1", AppPath: musicPath},
			{PID: 402, Executable: musicPath + "/Contents/XPCServices/Visualizer", Started: "2", AppPath: musicPath},
		},
	}}
}

func (a *fakeApps) IndexedApps() []appfeature.App {
	return []appfeature.App{{ID: "com.apple.Music", Name: "Music", Path: musicPath}, {ID: "com.apple.Safari", Name: "Safari", Path: safariPath}}
}

func (a *fakeApps) CatalogReady() error { return nil }

func (a *fakeApps) DiscoverUninstall(string) appfeature.Discovery { return appfeature.Discovery{} }

func (a *fakeApps) TrashUninstall(appfeature.UninstallSnapshot, map[string]bool) appfeature.TrashResult {
	return appfeature.TrashResult{}
}

func (a *fakeApps) TrashFolder() string { return "" }

func (a *fakeApps) RunningApps(list []appfeature.App) ([]appfeature.App, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var running []appfeature.App
	for _, app := range list {
		if len(a.processes[app.Path]) > 0 {
			running = append(running, app)
		}
	}
	return running, nil
}

func (a *fakeApps) QuitApp(app appfeature.App) (appfeature.QuitOutcome, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.quit = append(a.quit, app.Path)
	found := len(a.processes[app.Path])
	return appfeature.QuitOutcome{Found: found, Terminated: found}, nil
}

func (a *fakeApps) AppInstances(app appfeature.App) ([]appfeature.Instance, error) {
	a.mu.Lock()
	a.reads++
	reads, hook := a.reads, a.onInstances
	a.mu.Unlock()
	if hook != nil {
		hook(reads)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]appfeature.Instance(nil), a.processes[app.Path]...), nil
}

func (a *fakeApps) ForceQuittableApps(list []appfeature.App) ([]appfeature.App, error) {
	return a.RunningApps(list)
}

func (a *fakeApps) ForceQuitInstances(instances []appfeature.Instance) (appfeature.QuitOutcome, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.forced = append(a.forced, instances)
	if a.forceOutcome != nil {
		return *a.forceOutcome, nil
	}
	return appfeature.QuitOutcome{Found: len(instances), Killed: len(instances)}, nil
}

func (a *fakeApps) QuitAllApps() (appfeature.QuitAllOutcome, error) {
	return appfeature.QuitAllOutcome{}, nil
}

func (a *fakeApps) HideApp(app appfeature.App) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.hidden = append(a.hidden, app.Path)
	return nil
}

// restartProcess gives a process a new start time under the same ID and program, as a process that took a freed ID.
func (a *fakeApps) restartProcess(path string, pid int, started string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for i, instance := range a.processes[path] {
		if instance.PID == pid {
			a.processes[path][i].Started = started
		}
	}
}

// startProcess adds a process to an app, as an app that opens another window process would.
func (a *fakeApps) startProcess(path string, pid int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.processes[path] = append(a.processes[path], appfeature.Instance{PID: pid, Executable: path + "/Contents/MacOS/Helper", Started: "9", AppPath: path})
}

func (a *fakeApps) effects() (quit, hidden []string, forced int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.quit...), append([]string(nil), a.hidden...), len(a.forced)
}

// fakeWindows is a window engine with one Safari window. It records every effect.
type fakeWindows struct {
	mu        sync.Mutex
	placed    []api.WindowHandle
	applied   []api.LayoutKind
	focused   []api.WindowHandle
	neighbors []string
}

func (w *fakeWindows) Displays(context.Context) ([]api.DisplayInfo, error) {
	return []api.DisplayInfo{{ID: "main", Primary: true, Frame: api.Rect{Width: 1440, Height: 900}}}, nil
}

func (w *fakeWindows) Windows(_ context.Context, query api.WindowQuery) ([]api.WindowInfo, error) {
	window := api.WindowInfo{Handle: "w-safari", AppID: "com.apple.Safari", AppName: "Safari", Title: "Bank statement", DisplayID: "main"}
	if query.AppName != "" && query.AppName != window.AppName {
		return []api.WindowInfo{}, nil
	}
	return []api.WindowInfo{window}, nil
}

func (w *fakeWindows) Focus(_ context.Context, handle api.WindowHandle) (api.FocusResult, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.focused = append(w.focused, handle)
	return api.FocusResult{OK: true}, nil
}

func (w *fakeWindows) ApplyTo(_ context.Context, handle api.WindowHandle, _ api.WindowLayout, _ api.WindowManagementOptions) (api.ApplyResult, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.placed = append(w.placed, handle)
	return api.ApplyResult{OK: true, Outcome: "exact", Changed: true}, nil
}

func (w *fakeWindows) Apply(_ context.Context, layout api.WindowLayout, _ api.WindowManagementOptions) (api.ApplyResult, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.applied = append(w.applied, layout.Kind)
	return api.ApplyResult{OK: true, Outcome: "exact", Changed: true}, nil
}

func (w *fakeWindows) FocusNeighbor(_ context.Context, direction string, _ bool) (api.FocusResult, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.neighbors = append(w.neighbors, direction)
	return api.FocusResult{OK: true}, nil
}

func (w *fakeWindows) focusedNeighbors() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.neighbors...)
}

// fakeFrontmost puts Safari in front.
type fakeFrontmost struct{}

func (fakeFrontmost) Frontmost(context.Context) (platform.WindowApp, bool, error) {
	return platform.WindowApp{PID: 77, BundleID: "com.apple.Safari", Name: "Safari"}, true, nil
}

// fakeDesktops switches desktops and records each direction.
type fakeDesktops struct {
	mu       sync.Mutex
	switched []string
}

func (d *fakeDesktops) Supported() bool { return true }

func (d *fakeDesktops) Switch(_ context.Context, direction string) (platform.HelperResult, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.switched = append(d.switched, direction)
	return platform.HelperResult{}, nil
}

func (d *fakeDesktops) directions() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.switched...)
}

func (w *fakeWindows) placedHandles() []api.WindowHandle {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]api.WindowHandle(nil), w.placed...)
}

// desktopFixture is a runner whose programs reach a fake app lifecycle and window engine through the real desktop
// services, on a computer that can quit, force quit, hide and place windows.
type desktopFixture struct {
	*fixture
	apps     *fakeApps
	windows  *fakeWindows
	desktops *fakeDesktops
}

func newDesktopFixture(t *testing.T) *desktopFixture {
	t.Helper()
	apps, windows, desktops := newFakeApps(), &fakeWindows{}, &fakeDesktops{}
	f := newFixture(t, func(opts *Options) {
		opts.Apps = func() services.AppLifecycle { return apps }
		opts.Windows, opts.Desktops, opts.Frontmost, opts.OS = windows, desktops, fakeFrontmost{}, "darwin"
		opts.Capabilities = platform.NewCapabilities(platform.CapabilityAppRunning, platform.CapabilityAppQuit,
			platform.CapabilityAppForceQuit, platform.CapabilityAppHide, platform.CapabilityFrontmostApp)
	})
	return &desktopFixture{fixture: f, apps: apps, windows: windows, desktops: desktops}
}

// runTyped runs a program in a turn the user typed, the only turn whose force quit may ask.
func (f *desktopFixture) runTyped(body string) agent.Result {
	f.t.Helper()
	return f.runIn(effects.WithUserPresence(context.Background()), body)
}
