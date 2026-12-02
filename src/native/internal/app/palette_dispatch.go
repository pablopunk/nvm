package app

import (
	"context"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/search"
)

// paletteTargetAction is the primary action of the item's row, built only now that the user allowed the open: the
// action selecting the row on the palette runs, with its dismissal and completion. It runs on the UI thread.
func (p *App) paletteTargetAction(target paletteTarget, prompt string) (search.Action, error) {
	switch {
	case target.hostCommand != nil:
		return p.hostCommandAction(*target.hostCommand), nil
	case target.extension != nil:
		return p.extensionCommandAction(*target.extension, target.extensionCommand)
	case target.hit.Item.Kind == api.PaletteUpdate:
		return p.updateTargetAction(target)
	case target.hit.Item.Kind == api.PaletteNewExtension:
		return search.Action{Title: "Create", Run: func(h search.Host) { h.Push(p.builderComposerView(prompt)) }}, nil
	}
	return search.Action{}, fmt.Errorf("%s has nothing to open: %w", target.hit.Item.Title, api.ErrInvalidInput)
}

// extensionCommandAction is the primary action of a command's row, as the root builds the row.
func (p *App) extensionCommandAction(result manager.CommandResult, command api.Command) (search.Action, error) {
	m := p.extensionManager()
	if m == nil {
		return search.Action{}, fmt.Errorf("%w: %w", errPaletteTargetChanged, api.ErrInvalidInput)
	}
	one := result
	one.Commands = []api.Command{command}
	row := p.guardedCommandRow(m, one, commandRow(p, m, one, command, 0), command)
	action, ok := row.DefaultAction()
	if !ok {
		return search.Action{}, fmt.Errorf("%s has nothing to open: %w", command.Title, api.ErrInvalidInput)
	}
	return action, nil
}

// updateTargetAction is the action of the update entry: the compatibility row's, or the restart that installs the
// downloaded update.
func (p *App) updateTargetAction(target paletteTarget) (search.Action, error) {
	if target.hit.Target.Identity == compatibilityUpdateIdentity {
		if action, ok := p.compatibilityRootItem(target.updateState).DefaultAction(); ok {
			return action, nil
		}
		return search.Action{}, fmt.Errorf("%w: %w", errPaletteTargetChanged, api.ErrInvalidInput)
	}
	return search.Action{Title: target.hit.Item.Title, Dismiss: search.DismissAlways, Run: func(h search.Host) {
		if err := p.runUpdateOp(api.UpdateOpInstall, ""); err != nil {
			h.Toast(err.Error())
		}
	}}, nil
}

// onUIValue runs fn on the UI thread and returns its value, or false when ctx ends first; fn may still run then.
func onUIValue[T any](ctx context.Context, onUI func(func()), fn func() T) (T, bool) {
	answer := make(chan T, 1)
	onUI(func() { answer <- fn() })
	select {
	case value := <-answer:
		return value, true
	case <-ctx.Done():
		var none T
		return none, false
	}
}
