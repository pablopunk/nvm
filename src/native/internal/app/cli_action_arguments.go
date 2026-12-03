package app

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette/extview"
	"github.com/pablopunk/nvm/native/internal/shortcuts/actioncli"
)

// commandLineReason is the LaunchContext.Reason of a command line run that passed arguments.
const commandLineReason = "command-line"

// runExtensionCommandWithArguments runs an extension command the command line passed arguments to. The command's own
// declarations decide, here in the receiving instance, whether the arguments are accepted; anything else is refused
// before the extension runs. Accepted arguments reach the handler in its LaunchContext.
func (p *App) runExtensionCommandWithArguments(actionID string, entry extensionCommandEntry, args actioncli.Arguments) actioncli.Response {
	if !p.extensionMayRun(entry.extID) {
		return actioncli.Response{Outcome: actioncli.Rejected, Message: "the extension of " + entry.command.Title + " is turned off"}
	}
	accepted, err := entry.command.AcceptArguments(args)
	if err != nil {
		return actioncli.Response{Outcome: actioncli.Rejected, Message: err.Error() + "; nothing ran"}
	}
	launch := commandLineLaunch(accepted)
	if runsWithoutPalette(entry.command) {
		p.runExtensionCommandInPlaceWith(entry, launch)
		return actioncli.Response{Outcome: actioncli.Started}
	}
	title, _ := p.resolveShortcutTitle(actionID)
	deps := p.extensionViewDeps(p.extensionManager())
	p.Palette.OpenAction(title, extview.CommandActionWithLaunch(deps, entry.extID, commandAction(entry.command), launch, commandInitialView(entry.command)))
	return actioncli.Response{Outcome: actioncli.Opened}
}

func commandLineLaunch(accepted map[string]string) api.LaunchContext {
	return api.LaunchContext{Reason: commandLineReason, Arguments: accepted, StartedAtMs: searchClock.Now().UnixMilli()}
}

// refusesArgumentsOf reports whether actionID names a runnable action that is not an extension command, which never
// takes arguments.
func (p *App) refusesArgumentsOf(actionID string) bool {
	_, _, extensionCommand := splitExtensionCommandShortcutID(actionID)
	return !extensionCommand && p.actionRunnable(actionID)
}
