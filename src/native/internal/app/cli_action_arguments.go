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

// argumentRunAnswerWait bounds how long a request with arguments waits for the extension's answer, so a refusal of
// the arguments, which only the running extension can decide, reaches the command line. A longer run is reported as
// started and tells its own result.
const argumentRunAnswerWait = 10 * time.Second

// routedActionCommand is the first answer to a request and, for a run with arguments, where its end is heard.
type routedActionCommand struct {
	response actioncli.Response
	settled  <-chan argumentRunEnd
}

// argumentRunEnd is how an extension command run with arguments ended.
type argumentRunEnd struct {
	failure *api.Failure
	err     error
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
	settled := make(chan argumentRunEnd, 1)
	if runsWithoutPalette(entry.command) {
		p.runExtensionCommandInPlaceWith(entry, launch, func(failure *api.Failure, err error) { hear(settled, argumentRunEnd{failure, err}) })
		return routedActionCommand{response: actioncli.Response{Outcome: actioncli.Started}, settled: settled}
	}
	title, _ := p.resolveShortcutTitle(actionID)
	deps := p.extensionViewDeps(p.extensionManager())
	hearViewRun := func(failure *api.Failure) {
		if argumentsRefused(failure) && p.Palette != nil && p.Palette.Visible() {
			p.Hide()
		}
		hear(settled, argumentRunEnd{failure: failure})
	}
	p.Palette.OpenAction(title, extview.CommandActionWithLaunch(deps, entry.extID, commandAction(entry.command), launch, commandInitialView(entry.command), hearViewRun))
	return routedActionCommand{response: actioncli.Response{Outcome: actioncli.Opened}, settled: settled}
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

// awaitArgumentRun answers a run with arguments with how it ended, when it ends within argumentRunAnswerWait: a
// refusal of the arguments is rejected, so nothing ran, and any other failure failed. A run still going is answered as
// first routed.
func awaitArgumentRun(ctx context.Context, routed routedActionCommand) actioncli.Response {
	if routed.settled == nil {
		return routed.response
	}
	wait := time.NewTimer(argumentRunAnswerWait)
	defer wait.Stop()
	select {
	case end := <-routed.settled:
		return answerOfArgumentRun(routed.response, end)
	case <-wait.C:
	case <-ctx.Done():
	}
	return routed.response
}

func answerOfArgumentRun(first actioncli.Response, end argumentRunEnd) actioncli.Response {
	switch {
	case argumentsRefused(end.failure):
		return actioncli.Response{Outcome: actioncli.Rejected, Message: end.failure.Message + "; nothing ran"}
	case end.failure != nil:
		return actioncli.Response{Outcome: actioncli.Failed, Message: end.failure.Message}
	case end.err != nil:
		return actioncli.Response{Outcome: actioncli.Failed, Message: end.err.Error()}
	case first.Outcome == actioncli.Started:
		return actioncli.Response{Outcome: actioncli.Completed}
	}
	return first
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
