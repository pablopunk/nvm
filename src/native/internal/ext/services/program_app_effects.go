package services

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/effects"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// IndexedAppAt is the indexed app a path names, as the apps service acts on it. The built-in AI's gate names the app in
// its rows and questions from it, never from the program's words.
func (h *Handler) IndexedAppAt(path string) (api.App, error) {
	if err := h.require(api.CapabilityDesktopApps); err != nil {
		return api.App{}, err
	}
	app, err := h.indexedApp(path)
	if err != nil {
		return api.App{}, err
	}
	return api.App{ID: app.ID, Name: app.Name, Path: app.Path}, nil
}

// ForceQuitQuestion is the question the host's effect policy asks right now before a force quit of the indexed app at
// path, listing every live process it would end, with the identity of those processes (ID, program, start time and
// bundle) in Target. Running is false when the app has no live process, and a force quit
// then asks nothing and ends nothing. The built-in AI's gate asks this question first, and its confirmation allows the
// force quit only when the policy asks again about the same target, so the processes ended are the ones the user saw.
func (h *Handler) ForceQuitQuestion(path string) (question Question, running bool, err error) {
	if err := h.require(api.CapabilityDesktopApps); err != nil {
		return Question{}, false, err
	}
	lifecycle, err := h.lifecycle(platform.CapabilityAppForceQuit, "force quit")
	if err != nil {
		return Question{}, false, err
	}
	app, err := h.indexedApp(path)
	if err != nil {
		return Question{}, false, err
	}
	instances, err := lifecycle.AppInstances(featureApp(app))
	if err != nil {
		return Question{}, false, h.lifecycleFailure("force quit", err)
	}
	if len(instances) == 0 {
		return Question{}, false, nil
	}
	return h.effectQuestion(effects.QuestionFor(effects.OpForceQuitApp, instancesTarget(app, instances))), true, nil
}
