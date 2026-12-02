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

// A send to an idle chat starts the page's refresh ticks, so the question that follows the call shows without any key
// press: the send's refresh took a view that refreshes, but the ticks never started.
func TestASendToAnIdleChatRefreshesUntilTheQuestionShows(t *testing.T) {
	clock := fake.NewClock()
	ui := make(chan func(), 8)
	send := func(_ string, _ api.Invocation, done func(api.Result, *api.Failure)) {
		view := answeringChatView()
		done(api.Result{View: &view}, nil)
	}
	tick := func(_ context.Context, _ string, _ api.Invocation, done func(api.Result, *api.Failure)) {
		view := waitingChatView()
		done(api.Result{View: &view}, nil)
	}
	chats := &approvalChats{}
	s := NewSession(Deps{Chats: chats, Invoke: send, InvokeRefresh: tick, Clock: clock, OnUI: func(fn func()) { ui <- fn }}, aichats.ID, idleChatView())
	s.Open(&fakeHost{})
	t.Cleanup(s.close)

	if s.chatSpec().Answering {
		t.Fatal("an idle chat's composer says the turn answers")
	}
	s.chatOperation(api.Action{Kind: api.ActionChat, Op: api.ChatContinue, Chat: &api.ChatAction{ChatID: "c1", Message: "what does my selected text say"}}, "Send").Run(&fakeHost{})
	chats.answering = true
	if !s.chatSpec().Answering {
		t.Fatal("the page does not carry the store's answering turn to the composer")
	}
	clock.AwaitTimers(1)
	clock.Advance(time.Second)
	select {
	case fn := <-ui:
		fn()
	case <-time.After(5 * time.Second):
		t.Fatal("no refresh tick ran after the send")
	}

	messages := s.chatSpec().Messages
	if last := messages[len(messages)-1]; len(chats.sent) != 1 || last.Status != chat.StatusAwaiting || last.Tool == nil || last.Tool.ApprovalToken != "q1" {
		t.Fatalf("sent %v, last row %+v; want the waiting question", chats.sent, last)
	}
}
