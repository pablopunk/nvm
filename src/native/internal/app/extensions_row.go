package app

import (
	"context"
	"errors"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// extensionListRow is one installed extension. Its state is the accessory, its id and any reason the subtitle, and
// its folder, capabilities and diagnostics the detail pane of the chosen row.
func extensionListRow(p *App, ctl extensionController, l manager.Listing) search.Item {
	return search.Item{
		ID: l.ID, Title: extensionTitle(l), Subtitle: extensionSubtitle(l), Icon: design.FirstIcon(l.Icon), Tone: extensionTone(l),
		Accessory: extensionStateLabel(l), Detail: extensionDetailPane(l), Actions: extensionRowActions(p, ctl, l),
	}
}

func firstRunExtensionActions(p *App, id string) []search.Action {
	m := p.extensionManager()
	if m == nil || !m.HasRunAction(id) {
		return nil
	}
	var result manager.CommandResult
	for _, candidate := range m.CachedCommands() {
		if candidate.ExtensionID == id && candidate.Failure == nil {
			result = candidate
			break
		}
	}
	var eligible []api.Command
	for _, command := range result.Commands {
		if command.Validate() == nil && commandPlacedInSearch(command) && m.OperationsSupported(command.Requires) {
			eligible = append(eligible, command)
		}
	}
	if len(eligible) == 0 {
		return nil
	}
	itemFor := func(command api.Command) search.Item {
		row := commandRow(p, m, result, command, 0)
		return p.guardedCommandRow(m, result, row, command)
	}
	if len(eligible) == 1 {
		command := eligible[0]
		return []search.Action{{Title: "Run for the First Time", Run: func(h search.Host) {
			action, err := p.extensionCommandAction(result, command)
			if err != nil {
				h.Toast(err.Error())
				return
			}
			action.Run(h)
		}}}
	}
	return []search.Action{{Title: "Run for the First Time", Dismiss: search.DismissNever, Run: func(h search.Host) {
		items := make([]search.Item, 0, len(eligible))
		for _, command := range eligible {
			items = append(items, itemFor(command))
		}
		h.Push(&palette.View{Title: "Run " + extensionTitle(manager.Listing{ID: id, Title: result.Title}), Placeholder: "Choose an action", Search: func(q string) []search.Item {
			return search.RankScored(slices.Clone(items), q, search.ItemTexts)
		}})
	}}}
}

// extensionRowActions orders the actions so Enter is always safe: a disabled extension opens its review, a failed
// one resets, and a running one shows its source. Turning an extension off is never the primary action.
func extensionRowActions(p *App, ctl extensionController, l manager.Listing) []search.Action {
	var actions []search.Action
	if extensionCanEnable(l) {
		actions = append(actions, search.Action{Title: "Enable", Dismiss: search.DismissNever, Run: func(h search.Host) {
			h.Push(p.extensionReviewView(ctl, l))
		}})
	}
	if extensionDisabledByFailures(l) {
		actions = append(actions, search.Action{Title: "Reset", Dismiss: search.DismissNever, Run: func(h search.Host) {
			setExtensionEnabled(ctl, l.ID, true, h)
		}})
	}
	actions = append(actions, search.Action{Title: "Show Source", Run: func(h search.Host) {
		showExtensionSource(ctl, l, h)
	}})
	if p.ownedByBuilder(l.ID) {
		actions = append(actions, search.Action{Title: "Edit with AI", Run: func(h search.Host) {
			h.Push(p.startedChatView("builder", "", l.ID))
		}})
		if m := p.extensionManager(); m != nil && m.CanRestoreEdit(l.ID) {
			actions = append(actions, search.Action{Title: "Undo Last AI Edit", Dismiss: search.DismissNever, Run: func(h search.Host) {
				undoLastExtensionEdit(p, m, l.ID, h)
			}})
		}
	}
	if l.Enabled {
		actions = append(actions, firstRunExtensionActions(p, l.ID)...)
	}
	if l.Enabled {
		actions = append(actions, search.Action{Title: "Disable", Dismiss: search.DismissNever, Run: func(h search.Host) {
			setExtensionEnabled(ctl, l.ID, false, h)
		}})
	}
	if l.Enabled && p.declaresMenuBar(l.ID) {
		actions = append(actions, p.menuBarVisibilityAction(l.ID))
	}
	if l.Enabled {
		actions = append(actions, p.widgetActions(l.ID)...)
	}
	return append(actions,
		search.Action{Title: "Show in Folder", Label: palette.KeyLabel("⌃↵"), Mods: mod, Key: ui.KeyEnter, Run: func(h search.Host) {
			h.Hide()
			mygo.Shell.ShowItemInFolder(l.Dir)
		}},
		search.Action{Title: "Delete", Label: palette.KeyLabel("⌃⌫"), Mods: mod, Key: ui.KeyBackspace, Dismiss: search.DismissNever, Run: func(h search.Host) {
			deleteExtension(ctl, l.ID, h)
		}},
	)
}

func undoLastExtensionEdit(p *App, m interface {
	EditSnapshot(string) (map[string][]byte, *manager.EditRevision, error)
	RestoreEdit(context.Context, string, bool, *manager.EditRevision) (bool, error)
	List() []manager.Listing
}, id string, h search.Host) {
	var enabled bool
	found := false
	for _, listing := range m.List() {
		if listing.ID == id {
			enabled, found = listing.Enabled, true
			break
		}
	}
	if !found {
		h.Toast("This extension is no longer available.")
		return
	}
	_, revision, err := m.EditSnapshot(id)
	if err != nil {
		h.Toast(err.Error())
		return
	}
	published, err := m.RestoreEdit(context.Background(), id, enabled, revision)
	if err != nil {
		if errors.Is(err, manager.ErrEditConflict) {
			h.Toast("The extension changed since this edit; undo was not applied.")
		} else {
			h.Toast(err.Error())
		}
	} else {
		h.Toast("Last AI edit undone")
	}
	if published {
		p.extensionsStateChanged()
		h.Refresh()
	}
}

func setExtensionEnabled(ctl extensionController, id string, enable bool, h search.Host) {
	var err error
	if enable {
		err = ctl.Enable(id)
	} else {
		err = ctl.Disable(id)
	}
	if err != nil {
		h.Toast(err.Error())
	}
	h.Refresh()
}

func showExtensionSource(ctl extensionController, l manager.Listing, h search.Host) {
	source, err := ctl.Source(l.ID)
	if err != nil {
		h.Toast(err.Error())
		return
	}
	h.Push(extensionSourceView(extensionTitle(l), source))
}

func deleteExtension(ctl extensionController, id string, h search.Host) {
	if err := ctl.Uninstall(id); err != nil {
		h.Toast(err.Error())
	}
	h.Refresh()
}
