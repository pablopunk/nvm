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
