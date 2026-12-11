package pi

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/backend"
)

// readingRun answers every call, and reports the turn private once a call has run when private is set.
type readingRun struct {
	quietRun
	private bool
	ran     bool
}

func (r *readingRun) CallPictures(string) []agent.Picture { return nil }

func (r *readingRun) RunCall(backend.ToolCall) (string, agent.CallStatus) {
	r.ran = true
	return "read", agent.CallRan
}

func (r *readingRun) TurnIsPrivate() bool { return r.private && r.ran }

// toolResultsSent runs one reply in which the host calls a host tool, and returns the tool results sent back to it.
func toolResultsSent(t *testing.T, run agent.ExternalRun) []toolResultMessage {
	t.Helper()
	worker := &scriptedWorker{respond: func(kind string) []string {
		if kind == "prompt" {
			return []string{`{"type":"tool_call","callId":"c1","name":"read_clipboard","arguments":{}}`}
		}
		return []string{`{"type":"done"}`}
	}}
	if err := newTestEngine(worker, signedIn).Run(context.Background(), run, []backend.Message{userMessage("hi")}); err != nil {
		t.Fatal(err)
	}
	var results []toolResultMessage
	for _, line := range worker.lines {
		var result toolResultMessage
		if json.Unmarshal(line, &result) == nil && result.Type == "tool_result" {
			results = append(results, result)
		}
	}
	return results
}

// The host learns the turn became private with the answer to the call that made it so, and refuses its web tools from
// then on; a public turn's answer says nothing, so the web tools stay.
func TestTheHostLearnsATurnBecamePrivate(t *testing.T) {
	if results := toolResultsSent(t, &readingRun{private: true}); len(results) != 1 || !results[0].TurnPrivate {
		t.Fatalf("results = %+v, want the private mark", results)
	}
	if results := toolResultsSent(t, &readingRun{}); len(results) != 1 || results[0].TurnPrivate {
		t.Fatalf("results = %+v, want no private mark", results)
	}
}
