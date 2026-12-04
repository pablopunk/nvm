package services

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/effects"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	appfeature "github.com/pablopunk/nvm/native/internal/features/apps"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// AppLifecycle reads and controls the installed apps the host indexed: running state, quit, force quit, quit all and
// hide. The apps feature implements it; a build without one answers unavailable.
type AppLifecycle interface {
	// IndexedApps is every installed app the host index lists, two installs of one name included.
	IndexedApps() []appfeature.App
	// CatalogReady is nil once IndexedApps is a usable listing, and otherwise says why it is not yet: still loading,
	// or the scan failed. An empty listing before then means "not known", never "no apps".
	CatalogReady() error
	DiscoverUninstall(appPath string) appfeature.Discovery
	TrashUninstall(snapshot appfeature.UninstallSnapshot, values map[string]bool) appfeature.TrashResult
	TrashFolder() string
	RunningApps(list []appfeature.App) ([]appfeature.App, error)
	QuitApp(app appfeature.App) (appfeature.QuitOutcome, error)
	// AppInstances lists the live processes of app, and ForceQuitInstances ends exactly those that still run.
	// ForceQuittableApps keeps the apps of list that have one, read from the same snapshot.
	AppInstances(app appfeature.App) ([]appfeature.Instance, error)
	ForceQuittableApps(list []appfeature.App) ([]appfeature.App, error)
	ForceQuitInstances(instances []appfeature.Instance) (appfeature.QuitOutcome, error)
	// QuitAllApps asks every running app it can attribute to quit, and says which apps it left running.
	QuitAllApps() (appfeature.QuitAllOutcome, error)
	HideApp(app appfeature.App) error
}

// runningPaths returns the paths of the indexed apps that run, in request order. Paths the index does not list are
// not running.
func (h *Handler) runningPaths(ctx context.Context, raw json.RawMessage) ([]string, error) {
	var args protocol.PathsArgs
	if err := decodeArgs(raw, &args); err != nil {
		return nil, err
	}
	if len(args.Paths) > api.MaxRunningPaths {
		return nil, invalid("at most %d app paths can be checked at once", api.MaxRunningPaths)
	}
	lifecycle, err := h.lifecycle(platform.CapabilityAppRunning, "running status")
	if err != nil {
		return nil, err
	}
	listed, err := h.listedApps(args.Paths)
	if err != nil {
		return nil, err
	}
	if err := h.admitDesktopEffect(ctx); err != nil {
		return nil, err
	}
	running, err := lifecycle.RunningApps(listed)
	if err != nil {
		return nil, h.lifecycleFailure("running status", err)
	}
	return runningPathsInRequestOrder(args.Paths, running), nil
}

// quitApp quits or force quits one indexed app, under the desktop action rate limit. A force quit asks the user first,
// about the app's live processes.
func (h *Handler) quitApp(ctx context.Context, raw json.RawMessage, force bool) (api.QuitResult, error) {
	var args protocol.PathArgs
	if err := decodeArgs(raw, &args); err != nil {
		return api.QuitResult{}, err
	}
	action, capability := "quit", platform.CapabilityAppQuit
	if force {
		action, capability = "force quit", platform.CapabilityAppForceQuit
	}
	lifecycle, err := h.lifecycle(capability, action)
	if err != nil {
		return api.QuitResult{}, err
	}
	app, err := h.indexedApp(args.Path)
	if err != nil {
		return api.QuitResult{}, err
	}
	if !h.actions.allow() {
		return api.QuitResult{}, rateExceeded("app actions")
	}
	if force {
		return h.forceQuitApp(ctx, lifecycle, app, args.Path)
	}
	if err := h.admitEffect(ctx, effects.OpQuitApp, appTarget(app), h.resolveAppTarget(args.Path)); err != nil {
		return api.QuitResult{}, err
	}
	outcome, err := lifecycle.QuitApp(featureApp(app))
	if err != nil {
		return api.QuitResult{}, h.lifecycleFailure(action, err)
	}
	return quitResultOf(outcome), nil
}

// quitAllApps asks every running app to quit. It needs apps.control on top of desktop.apps; system grants it too. The
// user allows each call in the palette.
func (h *Handler) quitAllApps(ctx context.Context) ([]api.App, error) {
	if err := h.require(api.CapabilityAppsControl); err != nil {
		return nil, err
	}
	lifecycle, err := h.lifecycle(platform.CapabilityAppQuit, "quit all")
	if err != nil {
		return nil, err
	}
	if !h.actions.allow() {
		return nil, rateExceeded("app actions")
	}
	if err := h.admitEffect(ctx, effects.OpQuitAllApps, effects.EveryRunningApp, everyRunningApp); err != nil {
		return nil, err
	}
	outcome, err := lifecycle.QuitAllApps()
	if err != nil {
		return nil, h.lifecycleFailure("quit all", err)
	}
	h.tellAppsLeftRunning(outcome.LeftRunning)
	return apiApps(outcome.Asked), nil
}

// tellAppsLeftRunning shows, under the extension's title, the apps Quit All did not ask because it cannot tell which
// processes are theirs, so the user knows they still run. They are never in the asked apps the call returns.
func (h *Handler) tellAppsLeftRunning(apps []appfeature.App) {
	if len(apps) == 0 || h.deps.Notify == nil {
		return
	}
	names := make([]string, 0, len(apps))
	for _, app := range apps {
		names = append(names, app.Name)
	}
	h.deps.Notify(h.manifest.Title, "Left running, as Nevermind cannot tell which processes are theirs: "+strings.Join(names, ", "))
}

// hideApp hides one indexed app's windows. Only macOS can.
func (h *Handler) hideApp(ctx context.Context, raw json.RawMessage) error {
	var args protocol.PathArgs
	if err := decodeArgs(raw, &args); err != nil {
		return err
	}
	lifecycle, err := h.lifecycle(platform.CapabilityAppHide, "hide")
	if err != nil {
		return err
	}
	app, err := h.indexedApp(args.Path)
	if err != nil {
		return err
	}
	if !h.actions.allow() {
		return rateExceeded("app actions")
	}
	if err := h.admitEffect(ctx, effects.OpHideApp, appTarget(app), h.resolveAppTarget(args.Path)); err != nil {
		return err
	}
	if err := lifecycle.HideApp(featureApp(app)); err != nil {
		return h.lifecycleFailure("hide", err)
	}
	return nil
}

// lifecycle returns the app lifecycle port once the system supports the intent. A missing port or an unsupported
// intent answers unavailable, with the words the palette shows.
func (h *Handler) lifecycle(capability platform.Capability, action string) (AppLifecycle, error) {
	if h.deps.Apps == nil {
		return nil, unavailable("apps cannot be %s in this build", action)
	}
	if !h.appLifecycleSupported(capability) {
		return nil, unavailable("%s is not available on this system yet", action)
	}
	return h.deps.Apps, nil
}

// lifecycleFailure reports an app action the OS refused. A script's own reason goes to the HUD and the log, as the
// AppleScript failures of the host do. Any other failure is logged and shown with its message.
func (h *Handler) lifecycleFailure(action string, err error) error {
	var script appfeature.ScriptFailure
	if errors.As(err, &script) {
		result := api.ShellResult{ExitCode: script.ExitCode, Stderr: script.Stderr}
		h.reportAppleScriptFailure(result)
		return unavailable("%s", appleScriptReason(result))
	}
	reason := err.Error()
	h.logger.Warn("the app action failed", logx.F{"action": action, "reason": reason})
	if h.deps.Notify != nil {
		h.deps.Notify(h.manifest.Title, reason)
	}
	if errors.Is(err, platform.ErrDenied) {
		return permissionDenied(reason)
	}
	return unavailable("%s", reason)
}

// quitResultOf says a quit outcome in the API's terms. The app is quit when every process it had is gone, by exit or
// by a kill.
func quitResultOf(outcome appfeature.QuitOutcome) api.QuitResult {
	return api.QuitResult{
		WasRunning: outcome.Found > 0,
		Quit:       outcome.Found > 0 && outcome.Failed == 0 && outcome.Terminated+outcome.Killed == outcome.Found,
		Killed:     outcome.Killed > 0,
	}
}

// runningPathsInRequestOrder keeps the requested paths that the running apps include.
func runningPathsInRequestOrder(requested []string, running []appfeature.App) []string {
	marked := map[string]bool{}
	for _, app := range running {
		marked[app.Path] = true
	}
	out := []string{}
	for _, path := range requested {
		if marked[path] {
			out = append(out, path)
		}
	}
	return out
}

func featureApp(app platform.App) appfeature.App {
	return appfeature.App{ID: app.ID, Name: app.Name, Path: app.Path}
}

// apiApps is list as the api returns it, with the time the host first saw each app.
func apiApps(list []appfeature.App) []api.App {
	out := make([]api.App, 0, len(list))
	for _, app := range list {
		out = append(out, api.App{ID: app.ID, Name: app.Name, Path: app.Path, FirstSeenMs: app.FirstSeenAt})
	}
	return out
}

func (h *Handler) appLifecycleSupported(capability platform.Capability) bool {
	return h.deps.Apps != nil && h.deps.Capabilities.Supported(capability)
}
