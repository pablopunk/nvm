package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// "Already running" keeps its own code across the process boundary, so the other side can tell it from a failure.
func TestAlreadyRunningCrossesTheBoundaryWithItsOwnCode(t *testing.T) {
	failure := api.FailureOf(fmt.Errorf("the job is %w", api.ErrAlreadyRunning))
	if failure.Code != api.CodeAlreadyRunning {
		t.Fatalf("code = %q, want %q", failure.Code, api.CodeAlreadyRunning)
	}
	wire, err := json.Marshal(failure)
	if err != nil {
		t.Fatal(err)
	}
	var received api.Failure
	if err := json.Unmarshal(wire, &received); err != nil {
		t.Fatal(err)
	}
	back := ErrorOf(&received)
	if !errors.Is(back, api.ErrAlreadyRunning) || back.Error() != "the job is already running" {
		t.Fatalf("error = %v, want one that matches ErrAlreadyRunning", back)
	}
	if api.FailureOf(back).Code != api.CodeAlreadyRunning {
		t.Fatal("the code changed on the way back")
	}
}
