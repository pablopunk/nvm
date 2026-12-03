package services

import (
	"context"
	"errors"

	"github.com/pablopunk/nvm/native/internal/ext/effects"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// admitEffect is the admission of one desktop effect under the host's effect policy: the call must still be live, the
// policy must let it through, asking the user where its rule says so, and the call must still be live after the
// answer. Nothing reaches the operating system before it returns nil.
func (h *Handler) admitEffect(ctx context.Context, op effects.Op, target effects.Target, resolve func() (effects.Target, error)) error {
	if err := h.admitDesktopEffect(ctx); err != nil {
		return err
	}
	request := effects.Request{Op: op, Target: target, Resolve: resolve}
	if err := effects.Admit(ctx, request, h.askEffectQuestion); err != nil {
		return effectRefusal(err)
	}
	return h.admitDesktopEffect(ctx)
}

// askEffectQuestion asks the policy's question through the palette, as a destructive call asks.
func (h *Handler) askEffectQuestion(ctx context.Context, question effects.Question) error {
	if h.deps.Confirm == nil {
		return unavailable("this host cannot ask for approval, so %s did not run", question.Action)
	}
	return h.askUser(ctx, h.effectQuestion(question))
}

// effectQuestion is the policy's question as the palette shows it, under the extension's title.
func (h *Handler) effectQuestion(question effects.Question) Question {
	return Question{Extension: h.manifest.Identity.Title, Action: question.Action, Detail: question.Detail, Covers: question.Covers,
		Target: question.Target}
}

// effectRefusal says a policy refusal as a permission failure the palette shows. Other failures keep their own code.
func effectRefusal(err error) error {
	var refusal effects.Refusal
	if errors.As(err, &refusal) {
		return permissionDenied(refusal.Message)
	}
	return err
}

// appTarget is the host's identity of an indexed app: its platform id and path. The question names it and its path.
func appTarget(app platform.App) effects.Target {
	return effects.Target{Key: "app|" + app.ID + "|" + app.Path, Label: app.Name + " (" + app.Path + ")"}
}

// resolveAppTarget finds the indexed app at path again, for the check right before dispatch.
func (h *Handler) resolveAppTarget(path string) func() (effects.Target, error) {
	return func() (effects.Target, error) {
		app, err := h.indexedApp(path)
		if err != nil {
			return effects.Target{}, err
		}
		return appTarget(app), nil
	}
}

// everyRunningApp is the fixed target of quitting every running app.
func everyRunningApp() (effects.Target, error) {
	return effects.EveryRunningApp, nil
}
