package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/update"
)

// paletteTarget is one item of the palette catalog the built-in AI reaches: public metadata, how it is found, how the
// host classes it, and the source the action is built from when an open runs. Listing it builds no row and runs no
// extension code.
type paletteTarget struct {
	hit               codemode.PaletteHit
	terms             string
	navigationOnly    bool
	effect            string
	runsExtensionCode bool

	hostCommand      *command
	extension        *manager.CommandResult
	extensionCommand api.Command
	updateState      update.State
}

// paletteTargets is the catalog: Nevermind's commands, the commands of the running extensions, the current update entry
// and the builder's new extension entry. It reads only what the host already holds and runs on the UI thread.
func (p *App) paletteTargets() []paletteTarget {
	targets := p.hostCommandTargets()
	targets = append(targets, p.extensionCommandTargets()...)
	targets = append(targets, p.updateTargets()...)
	return append(targets, newExtensionTarget())
}

// findPaletteTarget is the catalog's item with identity now.
func (p *App) findPaletteTarget(identity string) (paletteTarget, bool) {
	for _, target := range p.paletteTargets() {
		if target.hit.Target.Identity == identity {
			return target, true
		}
	}
	return paletteTarget{}, false
}

func (p *App) hostCommandTargets() []paletteTarget {
	var targets []paletteTarget
	for _, cmd := range p.commands() {
		if isMenuBarToggle(cmd) {
			continue
		}
		cmd := cmd
		identity := hostCommandIdentity(cmd)
		targets = append(targets, paletteTarget{
			hit: codemode.PaletteHit{
				Item:   api.PaletteItem{Title: cmd.Title, Kind: api.PaletteCommand},
				Target: codemode.PaletteTarget{Identity: identity, Operation: "host|" + identity + "|" + cmd.Title},
			},
			terms:          cmd.Keywords,
			navigationOnly: navigationOnlyPaletteItems[identity],
			effect:         paletteEffects[identity+"|"+cmd.Title],
			hostCommand:    &cmd,
		})
	}
	return targets
}

// isMenuBarToggle reports a menu bar show or hide row. The catalog leaves them out: which way one goes is decided when
// it runs, not when the user approves it, and showing an item runs the extension's menu bar renderer.
func isMenuBarToggle(cmd command) bool {
	return strings.HasPrefix(cmd.ID, menuBarToggleIDPrefix)
}

// hostCommandIdentity names a command of Nevermind by its stable id, or by its title when it has none.
func hostCommandIdentity(cmd command) string {
	if cmd.ID != "" {
		return "nevermind:" + cmd.ID
	}
	return "nevermind:title:" + cmd.Title
}

// extensionCommandTargets are the commands the running extensions declared, as the manager already knows them, that the
// root lists for a query. Reading them never schedules discovery or a refresh, so a search runs no extension code.
func (p *App) extensionCommandTargets() []paletteTarget {
	m := p.extensionManager()
	if m == nil {
		return nil
	}
	var targets []paletteTarget
	for _, result := range m.KnownCommands() {
		if result.Failure != nil || isCommandPlacedBuiltIn(result.ExtensionID) || compatibilityReplacesUpdateRows(p, result.ExtensionID) {
			continue
		}
		revision, running := m.LoadRevision(result.ExtensionID)
		if !running {
			continue
		}
		builtIn := m.IsBuiltIn(result.ExtensionID)
		for _, command := range result.Commands {
			if !m.OperationsSupported(command.Requires) || !commandPlacedInSearch(command) {
				continue
			}
			targets = append(targets, extensionCommandTarget(result, command, revision, builtIn))
		}
	}
	return targets
}

func extensionCommandTarget(result manager.CommandResult, command api.Command, revision string, builtIn bool) paletteTarget {
	identity := extensionCommandIdentity(result.ExtensionID, command.ID)
	return paletteTarget{
		hit: codemode.PaletteHit{
			Item:   api.PaletteItem{Title: command.Title, Kind: api.PaletteExtensionCommand, Extension: result.Title},
			Target: codemode.PaletteTarget{Identity: identity, Operation: commandOperation(command), Revision: revision},
		},
		terms:             strings.Join(append(append([]string{}, command.Aliases...), command.Keywords...), " "),
		navigationOnly:    builtIn && navigationOnlyPaletteItems[identity],
		effect:            paletteEffects[identity],
		runsExtensionCode: !builtIn,
		extension:         &result,
		extensionCommand:  command,
	}
}

// extensionCommandIdentity names an extension's command by the extension and the command's own stable id.
func extensionCommandIdentity(extensionID, commandID string) string {
	return "extension:" + extensionID + ":" + commandID
}

// commandOperation names what selecting a command runs: its declaration less the words and looks a row shows, so a
// change of mode, view, actions or dismissal is a new operation.
func commandOperation(command api.Command) string {
	operation := struct {
		ID              string             `json:"id"`
		ActionID        string             `json:"actionId"`
		Requires        []api.Operation    `json:"requires"`
		InitialView     *api.View          `json:"initialView"`
		Mode            api.BackgroundMode `json:"mode"`
		DismissAfterRun bool               `json:"dismissAfterRun"`
		Actions         []api.Action       `json:"actions"`
		ActionPanel     *api.ActionPanel   `json:"actionPanel"`
	}{command.ID, command.ActionID, command.Requires, command.InitialView, command.Mode, command.DismissAfterRun, command.Actions, command.ActionPanel}
	data, _ := json.Marshal(operation)
	sum := sha256.Sum256(data)
	return "command|" + hex.EncodeToString(sum[:])
}

// updateTargets are the current update entry: the compatibility row while the backend refuses this client, else
// Restart to Update once an update is downloaded.
func (p *App) updateTargets() []paletteTarget {
	state := p.updateSnapshot().State
	switch {
	case p.compat.rejectsClient() && p.compatibilityAction(state) != nil:
		return []paletteTarget{updateTarget("Update Nevermind", compatibilityUpdateIdentity, string(state.Status),
			compatibilityUpdateEffect(state), state)}
	case state.Status == update.StatusDownloaded:
		return []paletteTarget{updateTarget("Restart to Update", restartToUpdateIdentity, "install|"+state.LatestVersion,
			"restarts Nevermind to install version "+state.LatestVersion, state)}
	}
	return nil
}

// The identities of the update entries.
const (
	compatibilityUpdateIdentity = "nevermind:updates:compatibility"
	restartToUpdateIdentity     = "nevermind:updates:restart"
)

func updateTarget(title, identity, operation, effect string, state update.State) paletteTarget {
	return paletteTarget{
		hit: codemode.PaletteHit{
			Item:   api.PaletteItem{Title: title, Kind: api.PaletteUpdate},
			Target: codemode.PaletteTarget{Identity: identity, Operation: "update|" + operation},
		},
		terms:       "update upgrade nevermind restart install",
		effect:      effect,
		updateState: state,
	}
}

func compatibilityUpdateEffect(state update.State) string {
	if state.Status == update.StatusDownloaded || state.Status == update.StatusInstalling {
		return "restarts Nevermind to install the downloaded update"
	}
	return "opens Updates and checks for a supported Nevermind version"
}

// newExtensionIdentity names the builder's new extension entry.
const newExtensionIdentity = "nevermind:new-extension-with-ai"

func newExtensionTarget() paletteTarget {
	return paletteTarget{
		hit: codemode.PaletteHit{
			Item:   api.PaletteItem{Title: createExtensionWithAITitle, Kind: api.PaletteNewExtension, TakesPrompt: true},
			Target: codemode.PaletteTarget{Identity: newExtensionIdentity, Operation: newExtensionIdentity},
		},
		terms:  builderEntryKeywords,
		effect: "starts a new AI builder chat; a prompt waits in its message box until you send it",
	}
}

// builderEntryKeywords find the builder's new extension entry by what a user calls it.
const builderEntryKeywords = "new extension create extension builder automate"
