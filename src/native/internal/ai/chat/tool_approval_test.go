package chat

import (
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/fixtures"
)

// TestAllowedCallRunsAfterTheUserAllowsIt checks the confirmation path: the row waits, then runs once allowed.
func TestAllowedCallRunsAfterTheUserAllowsIt(t *testing.T) {
	var runs atomic.Int32
	backend := fixtures.NewScriptedBackend(
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "d1", Name: "delete", Arguments: []string{`{"text":"old"}`}}),
		fixtures.TextReply("Deleted."),
	)
	f := newScriptedFixture(t, toolsOf(t, deleteTool(&runs)), backend)
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "delete old"); err != nil {
		t.Fatal(err)
	}
	f.awaitState(func(messages []Message) bool { return hasToolWith(messages, StatusAwaiting) })
	if runs.Load() != 0 {
		t.Fatal("the confirmed call ran before the user allowed it")
	}
	if err := f.answerWaiting(chat.ID, true); err != nil {
		t.Fatalf("answer: %v", err)
	}
	f.awaitTurn(chat.ID)
	if runs.Load() != 1 || !hasToolWith(f.messages(chat.ID), StatusComplete) {
		t.Fatalf("runs = %d after an allow", runs.Load())
	}
}

// TestRefusedCallNeverRunsAndTheModelIsTold checks that a refusal reaches the model as the user's answer.
func TestRefusedCallNeverRunsAndTheModelIsTold(t *testing.T) {
	var runs atomic.Int32
	backend := fixtures.NewScriptedBackend(
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "d1", Name: "delete", Arguments: []string{`{"text":"old"}`}}),
		fixtures.TextReply("Okay, I kept it."),
	)
	f := newScriptedFixture(t, toolsOf(t, deleteTool(&runs)), backend)
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "delete old"); err != nil {
		t.Fatal(err)
	}
	f.awaitState(func(messages []Message) bool { return hasToolWith(messages, StatusAwaiting) })
	if err := f.answerWaiting(chat.ID, false); err != nil {
		t.Fatalf("answer: %v", err)
	}
	f.awaitTurn(chat.ID)
	if runs.Load() != 0 || !hasToolWith(f.messages(chat.ID), StatusRefused) {
		t.Fatalf("runs = %d after a refusal", runs.Load())
	}
	if !strings.Contains(backend.Requests()[1], "The user did not allow this tool call.") {
		t.Fatal("the model was not told the call was refused")
	}
}

// TestDecideWithoutAPendingCallIsRefused checks the error when nothing waits for an answer.
func TestDecideWithoutAPendingCallIsRefused(t *testing.T) {
	f := newScriptedFixture(t, Toolset{}, fixtures.NewScriptedBackend())
	chat := f.newChat()
	if err := f.answerWaiting(chat.ID, true); err != ErrNothingToDecide {
		t.Fatalf("an answer = %v, want ErrNothingToDecide", err)
	}
}

// TestStopWhileAwaitingAnswerCancelsTheTurn checks Escape during a confirmation: nothing runs, the row is cancelled.
func TestStopWhileAwaitingAnswerCancelsTheTurn(t *testing.T) {
	var runs atomic.Int32
	backend := fixtures.NewScriptedBackend(
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "d1", Name: "delete", Arguments: []string{`{"text":"old"}`}}),
	)
	f := newScriptedFixture(t, toolsOf(t, deleteTool(&runs)), backend)
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "delete old"); err != nil {
		t.Fatal(err)
	}
	f.awaitState(func(messages []Message) bool { return hasToolWith(messages, StatusAwaiting) })
	f.svc.Stop(chat.ID)
	f.awaitTurn(chat.ID)
	rows := toolRows(f.messages(chat.ID))
	if runs.Load() != 0 || len(rows) != 1 || rows[0].Status != StatusCancelled {
		t.Fatalf("rows = %+v, runs = %d", rows, runs.Load())
	}
	if f.settled[len(f.settled)-1].Ending != EndStopped {
		t.Fatalf("the turn ended %+v, want stopped", f.settled[len(f.settled)-1])
	}
}

// TestStopWhileAToolRunsCancelsItsRow checks that a tool which waits on its context is cancelled with the turn.
func TestStopWhileAToolRunsCancelsItsRow(t *testing.T) {
	started := make(chan struct{})
	backend := fixtures.NewScriptedBackend(
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "w1", Name: "wait", Arguments: []string{`{}`}}),
	)
	f := newScriptedFixture(t, toolsOf(t, blockingTool(started)), backend)
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "wait"); err != nil {
		t.Fatal(err)
	}
	<-started
	f.svc.Stop(chat.ID)
	f.awaitTurn(chat.ID)
	if rows := toolRows(f.messages(chat.ID)); len(rows) != 1 || rows[0].Status != StatusCancelled {
		t.Fatalf("rows = %+v", rows)
	}
}

// TestAnAnswerForOneCallDoesNotAnswerAnother checks that an answer names its call: an allow or a refusal meant for another
// call is refused and the waiting call still waits, and the allow that names it runs it.
func TestAnAnswerForOneCallDoesNotAnswerAnother(t *testing.T) {
	var runs atomic.Int32
	backend := fixtures.NewScriptedBackend(
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "d1", Name: "delete", Arguments: []string{`{"text":"old"}`}}),
		fixtures.TextReply("Deleted."),
	)
	f := newScriptedFixture(t, toolsOf(t, deleteTool(&runs)), backend)
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "delete old"); err != nil {
		t.Fatal(err)
	}
	f.awaitState(func(messages []Message) bool { return hasToolWith(messages, StatusAwaiting) })
	pending, _ := f.svc.PendingApproval(chat.ID)
	stale := pending
	stale.CallID = "another-call"
	if err := f.svc.Approve(stale); err != ErrNothingToDecide {
		t.Fatalf("an allow for another call = %v, want ErrNothingToDecide", err)
	}
	if err := f.svc.Refuse(chat.ID, "another-call"); err != ErrNothingToDecide {
		t.Fatalf("a refusal for another call = %v, want ErrNothingToDecide", err)
	}
	if _, waiting := f.svc.PendingApproval(chat.ID); !waiting || runs.Load() != 0 {
		t.Fatal("an answer for another call answered the waiting one")
	}
	if err := f.svc.Approve(pending); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	f.awaitTurn(chat.ID)
	if runs.Load() != 1 {
		t.Fatalf("runs = %d after the named allow", runs.Load())
	}
}

// An allow taken from one turn never answers a later turn's call, even one with the same call ID.
func TestAnAllowFromAnEarlierTurnIsRefused(t *testing.T) {
	var runs atomic.Int32
	call := fixtures.ToolCall{ID: "d1", Name: "delete", Arguments: []string{`{"text":"old"}`}}
	backend := fixtures.NewScriptedBackend(fixtures.ToolCallReply("", call), fixtures.TextReply("Kept."),
		fixtures.ToolCallReply("", call), fixtures.TextReply("Kept."))
	f := newScriptedFixture(t, toolsOf(t, deleteTool(&runs)), backend)
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "delete old"); err != nil {
		t.Fatal(err)
	}
	f.awaitState(func(messages []Message) bool { return hasToolWith(messages, StatusAwaiting) })
	earlier, _ := f.svc.PendingApproval(chat.ID)
	if err := f.answerWaiting(chat.ID, false); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	if err := f.svc.Regenerate(chat.ID); err != nil {
		t.Fatal(err)
	}
	f.awaitState(func(messages []Message) bool { return hasToolWith(messages, StatusAwaiting) })
	if err := f.svc.Approve(earlier); err != ErrNothingToDecide {
		t.Fatalf("an allow from the earlier turn = %v, want ErrNothingToDecide", err)
	}
	if _, waiting := f.svc.PendingApproval(chat.ID); !waiting || runs.Load() != 0 {
		t.Fatal("an allow from the earlier turn ran the later call")
	}
	f.svc.Stop(chat.ID)
	f.awaitTurn(chat.ID)
}

// A model that reuses a call ID within one turn asks a new question: the allow of the first question never answers the
// second, and the transcript row of each question carries that question's own token.
func TestAnAllowOfAnEarlierQuestionInTheSameTurnIsRefused(t *testing.T) {
	var runs atomic.Int32
	call := fixtures.ToolCall{ID: "d1", Name: "delete", Arguments: []string{`{"text":"old"}`}}
	backend := fixtures.NewScriptedBackend(fixtures.ToolCallReply("", call), fixtures.ToolCallReply("", call), fixtures.TextReply("Done."))
	f := newScriptedFixture(t, toolsOf(t, deleteTool(&runs)), backend)
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "delete old twice"); err != nil {
		t.Fatal(err)
	}
	f.awaitState(func(messages []Message) bool { return hasToolWith(messages, StatusAwaiting) })
	first, _ := f.svc.PendingApproval(chat.ID)
	if token := awaitingToken(f.messages(chat.ID)); token == "" || token != first.Token {
		t.Fatalf("the waiting row carries the token %q; want the question's %q", token, first.Token)
	}
	if err := f.svc.Approve(first); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	f.awaitState(func(messages []Message) bool { return runs.Load() == 1 && hasToolWith(messages, StatusAwaiting) })
	second, _ := f.svc.PendingApproval(chat.ID)
	if second.Turn != first.Turn || second.CallID != first.CallID || second.Token == first.Token {
		t.Fatalf("second question %+v; want the same turn and call under a token other than %+v", second, first)
	}
	if token := awaitingToken(f.messages(chat.ID)); token != second.Token {
		t.Fatalf("the waiting row carries the token %q; want the second question's %q", token, second.Token)
	}
	if err := f.svc.Approve(first); err != ErrNothingToDecide {
		t.Fatalf("the first question's allow = %v, want ErrNothingToDecide", err)
	}
	if runs.Load() != 1 {
		t.Fatalf("runs = %d; the first question's allow ran the second call", runs.Load())
	}
	f.svc.Stop(chat.ID)
	f.awaitTurn(chat.ID)
}

func awaitingToken(messages []Message) string {
	for _, message := range messages {
		if message.Status == StatusAwaiting && message.Tool != nil {
			return message.Tool.ApprovalToken
		}
	}
	return ""
}

// TestRetentionKeepsTheQuestionAChatWaitsOn checks that expiring old chats evicts them and leaves an open chat's waiting
// question answerable: its row keeps the approval token the saved transcript never holds, and that token allows it.
func TestRetentionKeepsTheQuestionAChatWaitsOn(t *testing.T) {
	var runs atomic.Int32
	backend := fixtures.NewScriptedBackend(
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "d1", Name: "delete", Arguments: []string{`{"text":"old"}`}}),
		fixtures.TextReply("Deleted."),
	)
	f := newScriptedFixture(t, toolsOf(t, deleteTool(&runs)), backend)
	expired := recordedChat("expired", KindConversation, f.set.Clock.Now())
	mustInsert(t, f.store, expired)
	f.svc.Reload()
	f.set.Clock.Advance(RetentionWindow + time.Minute)
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "delete old"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.svc.Stop(chat.ID); f.awaitTurn(chat.ID) })
	f.awaitState(func(messages []Message) bool { return hasToolWith(messages, StatusAwaiting) })

	removed, err := f.svc.Expire()
	if err != nil {
		t.Fatal(err)
	}
	if _, kept := f.svc.Chat(expired.ID); kept || !slices.Contains(removed, expired.ID) {
		t.Fatalf("removed = %v; the expired chat was not evicted", removed)
	}
	allowAfterExpiry(t, f, chat.ID, awaitingToken(f.messages(chat.ID)))
	f.awaitTurn(chat.ID)
	if runs.Load() != 1 || !hasToolWith(f.messages(chat.ID), StatusComplete) {
		t.Fatalf("runs = %d after allowing with the token the row kept", runs.Load())
	}
}

// allowAfterExpiry allows the question of the row's token, as the chat page does: the store's question must be the one
// the row shows.
func allowAfterExpiry(t *testing.T, f *fixture, chatID, token string) {
	t.Helper()
	pending, waiting := f.svc.PendingApproval(chatID)
	if token == "" || !waiting || pending.Token != token {
		t.Fatalf("the waiting row carries the token %q after expiry; the store waits on %+v", token, pending)
	}
	if err := f.svc.Approve(pending); err != nil {
		t.Fatalf("Approve: %v", err)
	}
}
