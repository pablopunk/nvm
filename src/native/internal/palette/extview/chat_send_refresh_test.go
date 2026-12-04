package extview

import (
	"context"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/aichats"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// idleChatView is chat c1 with a settled answer and no refresh, as the built-in draws a chat that does not answer.
func idleChatView() api.View {
	view := waitingChatView()
	view.Refresh = nil
	view.Chat.Messages = []api.ChatMessage{{Role: "user", Content: "hi"}, {Role: "assistant", Content: "Hello."}}
	return view
}

// answeringChatView is chat c1 right after a send, in the gap before the call's row: it refreshes, and shows nothing
// running.
func answeringChatView() api.View {
	view := waitingChatView()
	view.Chat.Messages = []api.ChatMessage{{Role: "user", Content: "what does my selected text say"}, {Role: "assistant"}}
	return view
}

// chatRefreshes answers the page's periodic refreshes: each one waits in held until the test answers it.
type chatRefreshes struct {
	held []func(api.Result, *api.Failure)
}

func (r *chatRefreshes) invoke(_ context.Context, _ string, _ api.Invocation, done func(api.Result, *api.Failure)) {
	r.held = append(r.held, done)
}

// answer lands the refresh at index with view.
func (r *chatRefreshes) answer(index int, view api.View) {
	r.held[index](api.Result{View: &view}, nil)
}

// tickOnce advances the clock by one refresh period and runs the tick it queued on the UI thread.
func tickOnce(t *testing.T, clock *fake.Clock, ui chan func()) {
	t.Helper()
	clock.AwaitTimers(1)
	clock.Advance(time.Second)
	select {
	case fn := <-ui:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("no refresh tick reached the UI thread")
	}
	for len(ui) > 0 {
		(<-ui)()
	}
}

// A send to an idle chat starts the page's refresh ticks, so the question that follows the call shows without any key
// press: the send's refresh took a view that refreshes, but the ticks never started. A periodic refresh that began
// before an action refresh and lands after it is dropped: its stale transcript would stop the ticks and hide the
// question.
func TestASendToAnIdleChatRefreshesUntilTheQuestionShows(t *testing.T) {
	clock := fake.NewClock()
	ui := make(chan func(), 64)
	send := func(_ string, _ api.Invocation, done func(api.Result, *api.Failure)) {
		view := answeringChatView()
		done(api.Result{View: &view}, nil)
	}
	refreshes := &chatRefreshes{}
	chats := &approvalChats{}
	s := NewSession(Deps{Chats: chats, Invoke: send, InvokeRefresh: refreshes.invoke, Clock: clock, OnUI: func(fn func()) { ui <- fn }}, aichats.ID, idleChatView())
	host := &fakeHost{}
	s.Open(host)
	t.Cleanup(s.close)
	if s.chatSpec().Answering {
		t.Fatal("an idle chat's composer says the turn answers")
	}

	s.chatOperation(api.Action{Kind: api.ActionChat, Op: api.ChatContinue, Chat: &api.ChatAction{ChatID: "c1", Message: "what does my selected text say"}}, "Send", false).Run(host)
	chats.answering = true
	if !s.chatSpec().Answering {
		t.Fatal("the page does not carry the store's answering turn to the composer")
	}
	tickOnce(t, clock, ui)
	if len(refreshes.held) != 1 {
		t.Fatalf("%d periodic refreshes after the send; want one", len(refreshes.held))
	}
	s.refreshChat(host, "c1")
	refreshes.answer(0, idleChatView())
	if s.view.Refresh == nil || s.stopInterval == nil {
		t.Fatal("a stale periodic refresh replaced the action's transcript and stopped the ticks")
	}

	tickOnce(t, clock, ui)
	refreshes.answer(len(refreshes.held)-1, waitingChatView())
	messages := s.chatSpec().Messages
	if last := messages[len(messages)-1]; len(chats.sent) != 1 || last.Status != chat.StatusAwaiting || last.Tool == nil || last.Tool.ApprovalToken != "q1" {
		t.Fatalf("sent %v, last row %+v; want the waiting question", chats.sent, last)
	}
}
