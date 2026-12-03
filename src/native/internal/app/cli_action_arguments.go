package app

import (
	"context"
	"maps"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette/extview"
	"github.com/pablopunk/nvm/native/internal/shortcuts/actioncli"
)

// commandLineReason is the LaunchContext.Reason of a command line run that passed arguments.
const commandLineReason = "command-line"

// defaultArgumentRunAckWait bounds how long a request with arguments waits for its extension to confirm that it
// accepted them and started. Only the running extension can decide, and it may first finish a request it is busy
// with. With no confirmation in time the command line says the action may or may not run; it never reports success.
const defaultArgumentRunAckWait = 30 * time.Second

// routedActionCommand is the first answer to a request and, for a run with arguments, where its confirmation is heard.
type routedActionCommand struct {
	response actioncli.Response
	ends     <-chan argumentRunEnd
}

// argumentRunEnd is what was first heard of an extension command run with arguments: the extension accepted the
// arguments, or the run ended before it did.
type argumentRunEnd struct {
	accepted bool
	failure  *api.Failure
	err      error
}

// argumentRunListener hears an in-place command run with arguments.
type argumentRunListener struct {
	accepted func()
	settled  func(*api.Failure, error)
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
	ends := make(chan argumentRunEnd, 1)
	accepted := func() { hear(ends, argumentRunEnd{accepted: true}) }
	if runsWithoutPalette(entry.command) {
		p.runExtensionCommandInPlaceWith(entry, launch, argumentRunListener{
			accepted: accepted,
			settled:  func(failure *api.Failure, err error) { hear(ends, argumentRunEnd{failure: failure, err: err}) },
		})
		return routedActionCommand{response: actioncli.Response{Outcome: actioncli.Started}, ends: ends}
	}
	title, _ := p.resolveShortcutTitle(actionID)
	deps := p.extensionViewDeps(p.extensionManager())
	action := commandAction(entry.command)
	if !extview.CommandRunnable(deps, action) {
		return routedActionCommand{response: actioncli.Response{Outcome: actioncli.Failed, Message: entry.command.Title + " needs an operation unavailable on this system; nothing ran"}}
	}
	listener := extview.RunListener{Accepted: accepted, Settled: func(failure *api.Failure, owns bool) {
		p.closeRefusedArgumentRun(failure, owns)
		hear(ends, argumentRunEnd{failure: failure})
	}}
	p.Palette.OpenAction(title, extview.CommandActionWithLaunch(deps, entry.extID, action, launch, commandInitialView(entry.command), listener))
	return routedActionCommand{response: actioncli.Response{Outcome: actioncli.Opened}, ends: ends}
}

// closeRefusedArgumentRun hides the palette page a refused run opened, and only while that page is still the run's:
// a page the user dismissed or replaced meanwhile is left alone.
func (p *App) closeRefusedArgumentRun(failure *api.Failure, owns bool) {
	if argumentsRefused(failure) && owns && p.Palette != nil && p.Palette.Visible() {
		p.Hide()
	}
}

// hear records the first end of a run; a rerun of the same palette action is not the request's to answer.
func hear(settled chan argumentRunEnd, end argumentRunEnd) {
	select {
	case settled <- end:
	default:
	}
}

func commandLineLaunch(args actioncli.Arguments) api.LaunchContext {
	return api.LaunchContext{Reason: commandLineReason, Arguments: maps.Clone(map[string]string(args)), StartedAtMs: searchClock.Now().UnixMilli()}
}

func argumentsRefused(failure *api.Failure) bool {
	return failure != nil && failure.Code == api.CodeArgumentsRefused
}

// awaitArgumentRun answers a run with arguments once its extension confirmed it: started or opened when it accepted
// the arguments, rejected when it refused them, failed when the run ended first. With no confirmation within wait it
// is unconfirmed: the action may or may not run.
func awaitArgumentRun(ctx context.Context, routed routedActionCommand, wait time.Duration) actioncli.Response {
	if routed.ends == nil {
		return routed.response
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case end := <-routed.ends:
		return answerOfArgumentRun(routed.response, end)
	case <-timer.C:
	case <-ctx.Done():
	}
	return actioncli.Response{Outcome: actioncli.Unconfirmed, Message: "the extension did not confirm in time that it accepted the arguments; the action may or may not run"}
}

func answerOfArgumentRun(first actioncli.Response, end argumentRunEnd) actioncli.Response {
	switch {
	case end.accepted:
		return first
	case argumentsRefused(end.failure):
		return actioncli.Response{Outcome: actioncli.Rejected, Message: end.failure.Message + "; nothing ran"}
	case end.failure != nil:
		return actioncli.Response{Outcome: actioncli.Failed, Message: end.failure.Message}
	case end.err != nil:
		return actioncli.Response{Outcome: actioncli.Failed, Message: end.err.Error()}
	}
	return actioncli.Response{Outcome: actioncli.Unconfirmed, Message: "the run ended without confirming that it accepted the arguments"}
}

// argumentRunAckWait is how long this instance waits for an extension to confirm a run with arguments.
func (p *App) argumentRunAckWait() time.Duration {
	if p.argumentAckWait > 0 {
		return p.argumentAckWait
	}
	return defaultArgumentRunAckWait
}

// routeActionCommand routes a request on the UI thread and returns its routing, or a failure when ctx ends first.
func (p *App) routeActionCommand(ctx context.Context, route func() routedActionCommand) routedActionCommand {
	answer := make(chan routedActionCommand, 1)
	p.onUI(func() { answer <- route() })
	select {
	case routed := <-answer:
		return routed
	case <-ctx.Done():
		return routedActionCommand{response: actioncli.Response{Outcome: actioncli.Failed, Message: errNoAnswer.Error()}}
	}
}
