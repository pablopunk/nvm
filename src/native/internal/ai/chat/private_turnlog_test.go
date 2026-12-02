package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/fixtures"
	"github.com/pablopunk/nvm/native/internal/logx"
)

// failingAfterReadEngine reads the clipboard through the host, then fails with words that quote it.
type failingAfterReadEngine struct{}

func (failingAfterReadEngine) Run(_ context.Context, run agent.ExternalRun, _ []backend.Message) error {
	run.Step(1)
	text, _ := run.RunCall(backend.ToolCall{ID: "call_1", Type: "function", Function: backend.ToolFunction{Name: "peek", Arguments: "{}"}})
	return errors.New("could not use " + text)
}

// A private turn's failure reaches the log as a code only.
func TestAPrivateTurnsFailureIsLoggedAsACode(t *testing.T) {
	f := newScriptedFixture(t, toolsOf(t, peekTool()), fixtures.NewScriptedBackend())
	f.svc.opts.Engine = func(Chat) agent.Engine { return failingAfterReadEngine{} }
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "what is on my clipboard"); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	logged := false
	for _, entry := range f.logger.Recent(0) {
		if fields := fmt.Sprint(entry.Fields); strings.Contains(fields, privateCanary) {
			t.Fatalf("the log holds the private data: %s %s", entry.Message, fields)
		}
		logged = logged || (entry.Level == logx.Warn && entry.Fields["error_code"] == privateTurnErrorCode)
	}
	if !logged {
		t.Fatalf("no coded failure line in %+v", f.logger.Recent(0))
	}
}

// emptyAfterReadEngine reads the clipboard through the host and ends without a reply, as the pi host did when the
// provider ended its last step with an error.
type emptyAfterReadEngine struct{}

func (emptyAfterReadEngine) Run(_ context.Context, run agent.ExternalRun, _ []backend.Message) error {
	run.Step(1)
	_, _ = run.RunCall(backend.ToolCall{ID: "call_1", Type: "function", Function: backend.ToolFunction{Name: "peek", Arguments: "{}"}})
	run.Step(2)
	return nil
}

// A private turn that fails for a reason the app defines logs that reason, which holds nothing the turn read.
func TestAPrivateTurnsOwnFailureIsLoggedWithItsCause(t *testing.T) {
	f := newScriptedFixture(t, toolsOf(t, peekTool()), fixtures.NewScriptedBackend())
	f.svc.opts.Engine = func(Chat) agent.Engine { return emptyAfterReadEngine{} }
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "what is on my clipboard"); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	for _, entry := range f.logger.Recent(0) {
		if entry.Fields["error_code"] == privateTurnErrorCode {
			if entry.Fields["cause"] != "empty_reply" {
				t.Fatalf("the cause = %v, want empty_reply", entry.Fields["cause"])
			}
			return
		}
	}
	t.Fatalf("no coded failure line in %+v", f.logger.Recent(0))
}
