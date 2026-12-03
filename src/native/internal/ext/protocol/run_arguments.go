package protocol

import (
	"context"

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

type argumentsAcceptedKey struct{}

// WithArgumentsAccepted returns ctx carrying accepted, which the run of ctx calls once its arguments passed the check.
func WithArgumentsAccepted(ctx context.Context, accepted func()) context.Context {
	return context.WithValue(ctx, argumentsAcceptedKey{}, accepted)
}

// NoteArgumentsAccepted tells whoever started the run of ctx that its arguments were accepted. It returns whether
// anyone was listening.
func NoteArgumentsAccepted(ctx context.Context) bool {
	accepted, ok := ctx.Value(argumentsAcceptedKey{}).(func())
	if ok {
		accepted()
	}
	return ok
}
