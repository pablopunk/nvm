package protocol

import (
	"context"
	"sync"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// ServiceRun carries signals about the request that is running. OpArgumentsAccepted is the extension's word that the
// run's command line arguments passed its own check and its handler is starting; the host cannot verify it.
const (
	ServiceRun          = "run"
	OpArgumentsAccepted = "arguments-accepted"
)

// RefusedArguments is the failure of a run whose command line arguments the extension process refused before its
// handler ran. Only that check reports it; a handler's own error never maps to CodeArgumentsRefused.
type RefusedArguments struct{ Reason error }

func (e RefusedArguments) Error() string { return e.Reason.Error() }

// Failure is the wire failure of the refusal.
func (e RefusedArguments) Failure() api.Failure {
	return api.Failure{Code: api.CodeArgumentsRefused, Message: e.Error()}
}

// ArgumentsOutcome is how one run with command line arguments went, as its request lifecycle decided it, once:
// Accepted when the extension said it accepted them and its handler starts; otherwise the run ended before that, and
// its handler never ran, with Failure saying why (CodeArgumentsRefused for a refusal). Neither means the run ended
// without the extension ever confirming.
type ArgumentsOutcome struct {
	Accepted bool
	Failure  *api.Failure
}

type argumentsOutcomeKey struct{}

// argumentsReport delivers the first outcome of a run and drops the rest.
type argumentsReport struct {
	once   sync.Once
	report func(ArgumentsOutcome)
}

// WithArgumentsOutcome returns ctx carrying report, which hears the first outcome of the run started with ctx.
func WithArgumentsOutcome(ctx context.Context, report func(ArgumentsOutcome)) context.Context {
	return context.WithValue(ctx, argumentsOutcomeKey{}, &argumentsReport{report: report})
}

// ReportArgumentsAccepted reports that the extension accepted the arguments and its handler is starting.
func ReportArgumentsAccepted(ctx context.Context) {
	reportArgumentsOutcome(ctx, ArgumentsOutcome{Accepted: true})
}

// ReportArgumentsEnded reports that the run ended before the extension accepted its arguments, with why. It is
// ignored once the run was accepted.
func ReportArgumentsEnded(ctx context.Context, failure *api.Failure) {
	reportArgumentsOutcome(ctx, ArgumentsOutcome{Failure: failure})
}

func reportArgumentsOutcome(ctx context.Context, outcome ArgumentsOutcome) {
	if r, ok := ctx.Value(argumentsOutcomeKey{}).(*argumentsReport); ok {
		r.once.Do(func() { r.report(outcome) })
	}
}

// FailureOfCall is the failure of a call that returned err or answered with failure, or nil when it did neither.
func FailureOfCall(failure *api.Failure, err error) *api.Failure {
	if err == nil {
		return failure
	}
	return &api.Failure{Code: api.CodeUnavailable, Message: err.Error()}
}
