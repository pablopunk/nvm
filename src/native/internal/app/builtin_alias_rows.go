package app

import (
	"context"
	"runtime"
	"slices"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/builtins/appcommands"
	placesbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/places"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/systemcommands"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/search"
	"github.com/pablopunk/nvm/native/internal/shortcuts"
)

// builtInAliasTarget identifies a customizable row, with a title for built-ins that resolve it through search.
type builtInAliasTarget struct {
	actionID string
	title    string
}

// builtInAliasTargets lists the customizable rows of a command-placed built-in in action ID order.
func builtInAliasTargets(builtIn string) []builtInAliasTarget {
	var out []builtInAliasTarget
	switch builtIn {
	case systemcommands.ID:
		titles := systemcommands.Titles(platform.ShellLabelsFor(runtime.GOOS).SettingsCommand)
		for op, id := range systemRowActionIDs {
			out = append(out, builtInAliasTarget{actionID: id, title: titles[op]})
		}
	case placesbuiltin.ID:
		for _, id := range placeRowActionIDs {
			out = append(out, builtInAliasTarget{actionID: id})
		}
	case appcommands.ID:
		out = append(out, builtInAliasTarget{actionID: shortcuts.CommandQuitNevermind, title: appcommands.QuitTitle})
		out = append(out, builtInAliasTarget{actionID: shortcuts.CommandRestartNevermind, title: appcommands.RestartTitle})
	}
	slices.SortFunc(out, func(a, b builtInAliasTarget) int { return strings.Compare(a.actionID, b.actionID) })
	return out
}

// builtInRootRows are the rows of one command-placed built-in for q, plus rows matched by a saved alias.
func (p *App) builtInRootRows(ctx context.Context, builtIn, q string, bindings rootBindings) []search.Item {
	var out []search.Item
	found := map[string]bool{}
	for _, row := range builtInRows(ctx, p, builtIn, q) {
		if id := builtInRowActionID(builtIn, row); id != "" {
			row = p.withShortcutActions(row, id, bindings.shortcuts)
			row.Names = append(row.Names, bindings.aliases[id]...)
			found[id] = true
		}
		out = append(out, row)
	}
	if q == "" {
		return out
	}
	for _, entry := range builtInAliasTargets(builtIn) {
		if ctx.Err() != nil {
			return nil
		}
		if found[entry.actionID] || aliasMatchScore(bindings.aliases[entry.actionID], q) == 0 {
			continue
		}
		if row, ok := p.builtInAliasRow(ctx, builtIn, entry); ok {
			row = p.withShortcutActions(row, entry.actionID, bindings.shortcuts)
			row.Names = append(row.Names, bindings.aliases[entry.actionID]...)
			out = append(out, row)
		}
	}
	return out
}

func (p *App) builtInAliasRow(ctx context.Context, builtIn string, target builtInAliasTarget) (search.Item, bool) {
	if builtIn == placesbuiltin.ID {
		return p.builtInPlaceRow(placeRowID(target.actionID))
	}
	for _, row := range builtInRows(ctx, p, builtIn, target.title) {
		if builtInRowActionID(builtIn, row) == target.actionID {
			return row, true
		}
	}
	return search.Item{}, false
}
