package app

import (
	"context"
	"maps"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/palette/extview"
	"github.com/pablopunk/nvm/native/internal/shortcuts/actioncli"
)

// commandLineReason is the LaunchContext.Reason of a command line run that passed arguments.
const commandLineReason = "command-line"

// defaultArgumentRunAckWait bounds how long a request with arguments waits for its extension to confirm that it
// accepted them and started. Only the running extension can decide, and it may first finish a request it is busy
// with. With no confirmation in time the command line says the action may or may not run; it never reports success.
const defaultArgumentRunAckWait = 30 * time.Second

// routedActionCommand is the first answer to a request and, for a run with arguments, where its outcome is heard.
type routedActionCommand struct {
	response actioncli.Response
	outcomes <-chan protocol.ArgumentsOutcome
}

// runActionCommandWithArguments routes a request that carries arguments. Only an extension command can take them, so
// every other target is refused here, before any branch that would run it without them. The host forwards the values
// as given: the extension process checks them against the declarations of the code that runs.
func (p *App) runActionCommandWithArguments(actionID string, args actioncli.Arguments) routedActionCommand {
	if entry, ok := p.extensionShortcutCommand(actionID); ok {
		return p.runExtensionCommandWithArguments(actionID, entry, args)
	}
	if title, off := p.installedButOff(actionID); off {
		return refusedArguments("the extension " + title + " is installed but turned off on this machine; turn it on in Extensions")
	}
	return refusedArguments("only an extension command that declares arguments takes them; nothing ran")
}

func refusedArguments(message string) routedActionCommand {
	return routedActionCommand{response: actioncli.Response{Outcome: actioncli.Rejected, Message: message}}
}

func (p *App) runExtensionCommandWithArguments(actionID string, entry extensionCommandEntry, args actioncli.Arguments) routedActionCommand {
	if !p.extensionMayRun(entry.extID) {
		return refusedArguments("the extension of " + entry.command.Title + " is turned off")
	}
	launch := commandLineLaunch(args)
	outcomes := make(chan protocol.ArgumentsOutcome, 1)
	hearOutcome := func(accepted bool, failure *api.Failure) {
		select {
		case outcomes <- protocol.ArgumentsOutcome{Accepted: accepted, Failure: failure}:
		default: // a rerun from the palette page is not this request's to answer
		}
	}
	if runsWithoutPalette(entry.command) {
		p.runExtensionCommandInPlaceWith(entry, api.Invocation{Launch: launch, OnArgumentsOutcome: hearOutcome})
		return routedActionCommand{response: actioncli.Response{Outcome: actioncli.Started}, outcomes: outcomes}
	}
	title, _ := p.resolveShortcutTitle(actionID)
	deps := p.extensionViewDeps(p.extensionManager())
	listener := extview.RunListener{Outcome: hearOutcome, Settled: p.closeRefusedArgumentRun}
	p.Palette.OpenAction(title, extview.CommandActionWithLaunch(deps, entry.extID, commandAction(entry.command), launch, commandInitialView(entry.command), listener))
	return routedActionCommand{response: actioncli.Response{Outcome: actioncli.Opened}, outcomes: outcomes}
}

// closeRefusedArgumentRun hides the palette page a refused run opened, and only while that page is still the run's:
// a page the user dismissed or replaced meanwhile is left alone.
func (p *App) closeRefusedArgumentRun(failure *api.Failure, owns bool) {
	if argumentsRefused(failure) && owns && p.Palette != nil && p.Palette.Visible() {
		p.Hide()
	}
}

func commandLineLaunch(args actioncli.Arguments) api.LaunchContext {
	return api.LaunchContext{Reason: commandLineReason, Arguments: maps.Clone(map[string]string(args)), StartedAtMs: searchClock.Now().UnixMilli()}
}

func argumentsRefused(failure *api.Failure) bool {
	return failure != nil && failure.Code == api.CodeArgumentsRefused
}

// awaitArgumentRun answers a run with arguments with the outcome its request lifecycle reported: started or opened
// when the extension said it accepted the arguments, rejected when it refused them, failed when the run ended before
// its handler. With no outcome within wait it is unconfirmed: the action may or may not run. Nothing else, such as a
// palette deadline, decides the answer.
func awaitArgumentRun(ctx context.Context, routed routedActionCommand, wait time.Duration) actioncli.Response {
	if routed.outcomes == nil {
		return routed.response
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case outcome := <-routed.outcomes:
		return answerOfArgumentRun(routed.response, outcome)
	case <-timer.C:
	case <-ctx.Done():
	}
	if outcome, reported := reportedOutcome(routed.outcomes); reported {
		return answerOfArgumentRun(routed.response, outcome)
	}
	return actioncli.Response{Outcome: actioncli.Unconfirmed, Message: "the extension did not confirm in time that it accepted the arguments; the action may or may not run"}
}

func answerOfArgumentRun(first actioncli.Response, outcome protocol.ArgumentsOutcome) actioncli.Response {
	switch {
	case outcome.Accepted:
		return first
	case argumentsRefused(outcome.Failure):
		return actioncli.Response{Outcome: actioncli.Rejected, Message: outcome.Failure.Message + "; nothing ran"}
	case outcome.Failure != nil:
		return actioncli.Response{Outcome: actioncli.Failed, Message: outcome.Failure.Message + "; nothing ran"}
	}
	return actioncli.Response{Outcome: actioncli.Unconfirmed, Message: "the run ended without the extension confirming its arguments"}
}

// argumentRunAckWait is how long this instance waits for an extension to confirm a run with arguments.
func (p *App) argumentRunAckWait() time.Duration {
	if p.argumentAckWait > 0 {
		return p.argumentAckWait
	}
	return defaultArgumentRunAckWait
}

// reportedOutcome is an outcome that was reported when the wait ended, which a select that also saw the wait end may
// not have picked: an outcome that arrived in time always decides the answer.
func reportedOutcome(outcomes <-chan protocol.ArgumentsOutcome) (protocol.ArgumentsOutcome, bool) {
	select {
	case outcome := <-outcomes:
		return outcome, true
	default:
		return protocol.ArgumentsOutcome{}, false
	}
}
