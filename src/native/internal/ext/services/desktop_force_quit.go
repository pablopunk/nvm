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

// maxShownInstances bounds the processes a force quit question lists one by one.
const maxShownInstances = 5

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

// instancesTarget is the host's identity of an app's live processes, and the words that show them.
func instancesTarget(app platform.App, instances []appfeature.Instance) effects.Target {
	keys := make([]string, 0, len(instances))
	for _, instance := range instances {
		keys = append(keys, instance.Key())
	}
	slices.Sort(keys)
	return effects.Target{
		Key:   appTarget(app).Key + "|" + strings.Join(keys, "|"),
		Label: appTarget(app).Label + ": " + instancesLabel(instances),
	}
}

// instancesLabel names each process by its ID and program, up to maxShownInstances, and counts the rest.
func instancesLabel(instances []appfeature.Instance) string {
	var shown []string
	for _, instance := range instances[:min(len(instances), maxShownInstances)] {
		shown = append(shown, fmt.Sprintf("process %d (%s)", instance.PID, instance.Executable))
	}
	if extra := len(instances) - len(shown); extra > 0 {
		shown = append(shown, fmt.Sprintf("and %d more", extra))
	}
	return strings.Join(shown, ", ")
}
