package pi

import (
	"errors"
	"testing"

	"github.com/pablopunk/nvm/native/internal/backend"
)

// A reply whose last step ended in a provider error is a server failure, so the chat says the reply failed and the log
// keeps its code, instead of a finished reply with no text.
func TestAFailedLastStepIsAServerFailure(t *testing.T) {
	err := hostError(hostEvent{Type: "error", Code: modelFailedCode, Message: "Provider returned an empty response"})
	var typed *backend.Error
	if !errors.As(err, &typed) || typed.Kind != backend.KindServer || typed.Code != modelFailedCode {
		t.Fatalf("hostError = %#v, want a server failure with the model_failed code", err)
	}
}

// A model request the backend refused keeps the backend's answer, so the chat shows the credit or rate-limit notice.
func TestARefusedRequestKeepsTheBackendsAnswer(t *testing.T) {
	credits := hostError(hostEvent{Type: "error", Code: backendResponseCode, Status: 402,
		Body: `{"error":{"type":"insufficient_credits","message":"refused","estimated_credits":3,"balance":1}}`})
	var typed *backend.Error
	if !errors.As(credits, &typed) || typed.Kind != backend.KindInsufficientCredits || typed.CreditsInfo == nil {
		t.Fatalf("402 = %#v, want the insufficient-credits failure", credits)
	}
	limited := hostError(hostEvent{Type: "error", Code: backendResponseCode, Status: 429, RetryAfter: "7",
		Body: `{"error":{"type":"rate_limited","message":"slow down"}}`})
	if !errors.As(limited, &typed) || typed.Kind != backend.KindRateLimited || typed.RetryAfter.Seconds() != 7 {
		t.Fatalf("429 = %#v, want the rate-limit failure with its wait", limited)
	}
}
