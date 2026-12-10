// Package builtin runs the extensions compiled into Nevermind. A built-in is trusted and bundled: it runs in the host
// process, is always enabled, needs no review, and answers the same protocol methods as an extension child. Its
// service calls go through the same handler as a child's, so a built-in has no door the API does not have.
//
// Layer: ext. The package imports api, child, protocol, supervisor, platform and the standard library.
package builtin

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/child"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/ext/supervisor"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// Runner is the runtime of one built-in extension. It satisfies the calls the manager makes of a child runtime.
// There is no process to start or stop, so lifecycle calls do nothing and its state is always running.
type Runner struct {
	ext     api.Extension
	context child.DirectContext
	serve   func(context.Context, protocol.ServiceCall) protocol.ServiceReply
}

// New prepares the runtime of ext. serve answers the extension's service calls in the host process, with the context
// of the call they serve: it tells a service which method made the call, as a child's supervisor does.
func New(ext api.Extension, clock platform.Clock, serve func(context.Context, protocol.ServiceCall) protocol.ServiceReply) *Runner {
	return &Runner{
		ext: ext,
		context: child.NewDirectContext(ext.Manifest().Identity, clock, func(call protocol.ServiceCall) protocol.ServiceReply {
			return serve(context.Background(), call)
		}),
		serve: serve,
	}
}

// servingCall returns the runner one call of method runs with: its services see the method, and outlive the call's
// budget as a child's services do, so a wait for the user is not cut short, but end with an AI turn's scope. The caller
// calls release once the call is answered.
func (r *Runner) servingCall(ctx context.Context, method string) (call *Runner, release func()) {
	if r.serve == nil {
		return r, func() {}
	}
	nested, release := protocol.NestedServiceContext(ctx)
	serviceCtx := protocol.WithRunAttempts(protocol.WithRequestMethod(nested, method))
	serving := *r
	serving.context = r.context.Serving(func(request protocol.ServiceCall) protocol.ServiceReply {
		return r.serve(serviceCtx, request)
	})
	return &serving, release
}

// Provides reports whether the extension implements the protocol method.
func (r *Runner) Provides(method string) bool {
	switch method {
	case protocol.MethodCommands:
		_, ok := r.ext.(api.CommandProvider)
		return ok
	case protocol.MethodRoot:
		_, ok := r.ext.(api.RootProvider)
		return ok
	case protocol.MethodSearch:
		_, ok := r.ext.(api.SearchProvider)
		return ok
	case protocol.MethodRun:
		_, ok := r.ext.(api.ActionHandler)
		return ok
	case protocol.MethodLoad:
		_, ok := r.ext.(api.DataLoader)
		return ok
	case protocol.MethodMenuBars, protocol.MethodMenuBarTriggers:
		_, ok := r.ext.(api.MenuBarProvider)
		return ok
	case protocol.MethodWidgets:
		_, ok := r.ext.(api.WidgetProvider)
		return ok
	case protocol.MethodRestoreWindow:
		_, ok := r.ext.(api.WindowRestorer)
		return ok
	case protocol.MethodRowActions:
		_, ok := r.ext.(api.RowActionProvider)
		return ok
	case protocol.MethodAITool:
		_, ok := r.ext.(api.AIToolHandler)
		return ok
	case protocol.MethodDescribeAITool:
		_, ok := r.ext.(api.AIToolDescriber)
		return ok
	}
	return false
}

// Offers is Status and Provides: a built-in's answer never changes.
func (r *Runner) Offers(method string) (supervisor.Status, bool) {
	return r.Status(), r.Provides(method)
}

// Status is always running: a built-in has no start-up to fail.
func (r *Runner) Status() supervisor.Status {
	return supervisor.Status{State: supervisor.StateRunning}
}

// Start, Stop and Reset do nothing: a built-in is compiled in and always available.
func (r *Runner) Start() {}

// Stop does nothing; see Start.
func (r *Runner) Stop() {}

// Reset does nothing; see Start.
func (r *Runner) Reset() {}

// WaitFor returns once pred holds for the status, which for a built-in is at once, or when ctx ends.
func (r *Runner) WaitFor(ctx context.Context, pred func(supervisor.Status) bool) error {
	if pred(r.Status()) {
		return nil
	}
	<-ctx.Done()
	return ctx.Err()
}

// Call runs one protocol method on the calling goroutine's behalf. The work runs on its own goroutine so that ctx,
// which carries the budget, ends the call even when the extension is slow. A built-in cannot be killed, so an overrun
// call finishes in the background and its answer is dropped.
func (r *Runner) Call(ctx context.Context, method, query string, invocation *api.Invocation) (protocol.Response, error) {
	answered := make(chan protocol.Response, 1)
	go func() {
		response := r.answer(ctx, method, query, invocation)
		if method == protocol.MethodRun && invocation != nil && len(invocation.Launch.Arguments) != 0 {
			protocol.ReportArgumentsEnded(ctx, response.Failure)
		}
		answered <- response
	}()
	select {
	case response := <-answered:
		return response, nil
	case <-ctx.Done():
		return protocol.Response{}, ctx.Err()
	}
}

// Load runs a data loader and returns its items, as a child's Load does.
func (r *Runner) Load(ctx context.Context, loader string) ([]api.Item, error) {
	response, err := r.Call(ctx, protocol.MethodLoad, "", &api.Invocation{Ref: api.ActionRef{ID: loader}})
	if err != nil {
		return nil, err
	}
	if response.Failure != nil {
		return nil, &supervisor.CallError{Failure: *response.Failure}
	}
	var items []api.Item
	if err := json.Unmarshal(response.Data, &items); err != nil {
		return nil, fmt.Errorf("load returned items that are not valid: %w", api.ErrInvalidInput)
	}
	return items, nil
}

// answer runs one method and encodes its result. A panic in the extension becomes an internal failure.
func (r *Runner) answer(ctx context.Context, method, query string, invocation *api.Invocation) (response protocol.Response) {
	defer func() {
		if recovered := recover(); recovered != nil {
			response = protocol.Response{Failure: child.PanicFailure(recovered)}
		}
	}()
	serving, release := r.servingCall(ctx, method)
	defer release()
	call, finishEvidence := serving.observedCall()
	defer func() { response.SnapshotEvidence = finishEvidence() }()
	data, err := call.dispatch(ctx, method, query, invocation)
	if refused, ok := err.(protocol.RefusedArguments); ok {
		failure := refused.Failure()
		return protocol.Response{Failure: &failure}
	}
	if err != nil {
		failure := api.FailureOf(err)
		return protocol.Response{Data: data, Failure: &failure}
	}
	return protocol.Response{Data: data}
}
