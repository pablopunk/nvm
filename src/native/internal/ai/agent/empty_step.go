package agent

import (
	"errors"

	"github.com/pablopunk/nvm/native/internal/backend"
)

// EmptyStepResends bounds how often a model step is sent again after it ended before the model sent anything. A
// route's provider can do that now and then, most often for the step after a short tool result: OpenRouter reports it
// as "Provider returned an empty response", a provider can end the step with no text and no tool call, and a stream can
// drop. Nothing reached the user and no tool ran, so sending the same step again is safe.
const EmptyStepResends = 2

// errModelSentNothing is the failure of a step that still finished with nothing after its resends.
var errModelSentNothing = &backend.Error{Kind: backend.KindServer, Code: backend.CodeModelFailed,
	Message: "the model sent an empty response", Retryable: true}

// modelStepResentWhenEmpty is one model step, sent again up to EmptyStepResends times while it ends before the model
// sent anything, with no answer from the backend that refuses it. A step that still finished with nothing fails with
// errModelSentNothing, so the chat says the model failed instead of showing an empty reply.
func (r *turnRun) modelStepResentWhenEmpty() (backend.Message, error) {
	for resends := 0; ; resends++ {
		assistant, sent, err := r.modelStep()
		if sent || r.ctx.Err() != nil || !endsBeforeOutput(err) {
			return assistant, err
		}
		if resends == EmptyStepResends {
			return assistant, finalEmptyStepError(err)
		}
	}
}

// finalEmptyStepError is the failure of a step that ended before output on its last send: its own failure, or
// errModelSentNothing for a clean finish with nothing.
func finalEmptyStepError(err error) error {
	if err == nil {
		return errModelSentNothing
	}
	return err
}

// endsBeforeOutput reports whether err ends a step that sent nothing in a way worth sending again: a clean finish, or a
// failure of the stream itself, such as the provider's empty response, a stream cut before its end, or a dropped
// connection. An answer of the backend that refuses the request, such as a credit or rate limit or the AI kill switch,
// carries its error status and is final. So are a timeout, which would only make the user wait again, and the turn's
// own ends.
func endsBeforeOutput(err error) bool {
	if err == nil {
		return true
	}
	var typed *backend.Error
	if !errors.As(err, &typed) || typed.Status >= 400 {
		return false
	}
	switch typed.Kind {
	case backend.KindServer, backend.KindBadResponse, backend.KindOffline:
		return true
	}
	return false
}
