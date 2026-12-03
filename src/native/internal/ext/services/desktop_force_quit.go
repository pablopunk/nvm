package services

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/effects"
	appfeature "github.com/pablopunk/nvm/native/internal/features/apps"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// forceQuitApp ends the live processes of app the user was shown. The answer binds those processes, by ID, program
// and start time; the host lists them again after the answer and refuses when they changed, and then kills exactly
// them, never looking an app up by name. An app with no live process is not running, so nothing is asked.
func (h *Handler) forceQuitApp(ctx context.Context, lifecycle AppLifecycle, app platform.App, path string) (api.QuitResult, error) {
	instances, err := lifecycle.AppInstances(featureApp(app))
	if err != nil {
		return api.QuitResult{}, h.lifecycleFailure("force quit", err)
	}
	if len(instances) == 0 {
		return api.QuitResult{}, nil
	}
	resolve := func() (effects.Target, error) {
		current, err := h.indexedApp(path)
		if err != nil {
			return effects.Target{}, err
		}
		live, err := lifecycle.AppInstances(featureApp(current))
		if err != nil {
			return effects.Target{}, err
		}
		return instancesTarget(current, live), nil
	}
	if err := h.admitEffect(ctx, effects.OpForceQuitApp, instancesTarget(app, instances), resolve); err != nil {
		return api.QuitResult{}, err
	}
	outcome, err := lifecycle.ForceQuitInstances(instances)
	if err != nil {
		return api.QuitResult{}, h.lifecycleFailure("force quit", err)
	}
	return quitResultOf(outcome), nil
}

// instancesTarget is the host's identity of an app's live processes, and the words that show them: the label counts
// them, and the question lists every one of them, by ID and program.
func instancesTarget(app platform.App, instances []appfeature.Instance) effects.Target {
	keys := make([]string, 0, len(instances))
	covers := make([]string, 0, len(instances))
	for _, instance := range instances {
		keys = append(keys, instance.Key())
		covers = append(covers, fmt.Sprintf("Process %d: %s", instance.PID, instance.Executable))
	}
	slices.Sort(keys)
	return effects.Target{
		Key:    appTarget(app).Key + "|" + strings.Join(keys, "|"),
		Label:  appTarget(app).Label + ", " + processCount(len(instances)),
		Covers: covers,
	}
}

func processCount(n int) string {
	if n == 1 {
		return "1 process"
	}
	return fmt.Sprintf("%d processes", n)
}

// forceQuittableApps lists the indexed apps force quit can end, from the one snapshot a force quit checks against.
// Nevermind is never in it, and a system that cannot attribute processes to apps lists none.
func (h *Handler) forceQuittableApps(ctx context.Context) ([]api.App, error) {
	if h.deps.Apps != nil && !h.appLifecycleSupported(platform.CapabilityAppForceQuit) {
		return []api.App{}, nil
	}
	lifecycle, err := h.lifecycle(platform.CapabilityAppForceQuit, "force quit")
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	eligible, err := lifecycle.ForceQuittableApps(lifecycle.IndexedApps())
	if err != nil {
		return nil, h.lifecycleFailure("force quit", err)
	}
	return apiApps(eligible), nil
}
