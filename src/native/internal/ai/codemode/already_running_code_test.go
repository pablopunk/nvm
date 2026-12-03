package codemode

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// A job that is already running is not a failure the model should read as internal.
func TestTheModelReadsAlreadyRunningAsItIs(t *testing.T) {
	if got := modelSafeErrorCode(api.CodeAlreadyRunning); got != api.CodeAlreadyRunning {
		t.Fatalf("code = %q, want %q", got, api.CodeAlreadyRunning)
	}
}
