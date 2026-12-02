package agent

import (
	"errors"

	"github.com/pablopunk/nvm/native/internal/backend"
)

// EmptyStepResends bounds how often a model step is sent again after the provider ended it without sending anything.
// A route's provider can do that now and then, most often for the step after a short tool result: OpenRouter reports
// it as "Provider returned an empty response", and a provider can also end the step with no text and no tool call.
// Nothing reached the user and no tool ran, so sending the same step again is safe.
const EmptyStepResends = 2

// modelStepResentWhenEmpty is one model step, sent again up to EmptyStepResends times while the provider ends it
// without sending anything.
func (r *turnRun) modelStepResentWhenEmpty() (backend.Message, error) {
	for resends := 0; ; resends++ {
		assistant, sent, err := r.modelStep()
		if sent || resends == EmptyStepResends || r.ctx.Err() != nil || !endsAnEmptyStep(err) {
			return assistant, err
		}
	}
}

// endsAnEmptyStep reports whether err ends a step that sent nothing the way a provider's empty step ends: as a finished
// step, or as the provider's empty response. Every other failure, such as a refusal, a paused route or a failed route
// lookup, is never sent again.
func endsAnEmptyStep(err error) bool {
	if err == nil {
		return true
	}
	var typed *backend.Error
	return errors.As(err, &typed) && typed.Code == backend.CodeProviderEmptyResponse
}
