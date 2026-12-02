package chat

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/fixtures"
)

// selectionQuestion is what read_selection's Prepare asks once it named the app and window.
const selectionQuestion = "Read the text selected in Ardia, window “Personal”?"

// slowlyPreparedTool is a confirming tool whose Prepare waits for release, as read_selection waits to name the window.
func slowlyPreparedTool(t *testing.T, runs *atomic.Int32) (agent.Tool, func()) {
	release := make(chan struct{})
	var once sync.Once
	releaseOnce := func() { once.Do(func() { close(release) }) }
	t.Cleanup(releaseOnce)
	tool := deleteTool(runs)
	tool.Name, tool.Label = "read_selection", "Reading the selected text"
	tool.Prepare = func(context.Context, json.RawMessage) (agent.Prepared, error) {
		<-release
		return agent.Prepared{Input: selectionQuestion}, nil
	}
	return tool, releaseOnce
}

// A reply that asked for calls, before the first call's row: the gap read_selection's Prepare spends naming the window.
func askedForCallsWithNoRowYet(messages []Message) bool {
	last := messages[len(messages)-1]
	return last.Author == AuthorAssistant && len(last.Calls) > 0 && len(toolRows(messages)) == 0
}

// The chat stays busy in the gap between a call and its row, when the transcript shows nothing running, and the
// question's row, with the prepared request and the token Allow presents, comes right after the call is prepared.
func TestAQuestionShowsRightAfterASlowPrepare(t *testing.T) {
	var runs atomic.Int32
	tool, release := slowlyPreparedTool(t, &runs)
	backend := fixtures.NewScriptedBackend(
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "s1", Name: "read_selection", Arguments: []string{`{"text":"x"}`}}),
		fixtures.TextReply("It says hello."),
	)
	f := newScriptedFixture(t, toolsOf(t, tool), backend)
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "what does my selected text say"); err != nil {
		t.Fatal(err)
	}
	f.awaitState(askedForCallsWithNoRowYet)
	if !f.svc.Busy(chat.ID) {
		t.Fatal("the chat is not busy while the call is prepared; its view stops refreshing")
	}

	release()
	f.awaitState(func(messages []Message) bool { return hasToolWith(messages, StatusAwaiting) })

	pending, waits := f.svc.PendingApproval(chat.ID)
	row := toolRows(f.messages(chat.ID))[0]
	if !waits || row.Tool.Input != selectionQuestion || row.Tool.ApprovalToken == "" || row.Tool.ApprovalToken != pending.Token {
		t.Fatalf("row %+v, pending %+v (%v); want the prepared question with the waiting token", row.Tool, pending, waits)
	}
	if err := f.answerWaiting(chat.ID, true); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	if runs.Load() != 1 || f.svc.Busy(chat.ID) {
		t.Fatalf("runs = %d, busy %v after the allow; want one run and a settled chat", runs.Load(), f.svc.Busy(chat.ID))
	}
}
