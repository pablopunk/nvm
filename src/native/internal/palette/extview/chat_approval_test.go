package extview

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/aichats"
)

// approvalChats is the chat store as the chat page sees it: one waiting call, and a record of every send, refusal and
// allow that reaches it.
type approvalChats struct {
	ChatPages
	pending   chat.Approval
	waiting   bool
	answering bool
	sent      []string
	typed     []bool
	refused   []string
	approved  []chat.Approval
}

func (c *approvalChats) Send(_, text string, _ chat.Attachments, typedByUser bool) error {
	c.sent = append(c.sent, text)
	c.typed = append(c.typed, typedByUser)
	return nil
}

func (c *approvalChats) Refuse(_, callID string) error {
	c.refused = append(c.refused, callID)
	return nil
}

func (c *approvalChats) PendingApproval(string) (chat.Approval, bool) { return c.pending, c.waiting }

func (c *approvalChats) Answering(string) bool { return c.answering }

func (c *approvalChats) Approve(approval chat.Approval) error {
	if !c.waiting || !sameApproval(approval, c.pending) {
		return chat.ErrNothingToDecide
	}
	c.approved = append(c.approved, approval)
	return nil
}

// sameApproval reports whether two approvals name one question with one answer.
func sameApproval(a, b chat.Approval) bool {
	return a.ChatID == b.ChatID && a.Turn == b.Turn && a.CallID == b.CallID && a.Token == b.Token && a.Scope == b.Scope
}

// waitingChatView is the built-in's transcript of chat c1 with call d1 waiting for the user.
func waitingChatView() api.View {
	view := aichats.LoadingChatView("c1")
	view.Chat.Messages = []api.ChatMessage{
		{Role: "user", Content: "open github.com"},
		{Role: "assistant", Tool: &api.ChatTool{CallID: "d1", Name: "open_url", Status: "waiting", Detail: "https://github.com/", ApprovalToken: "q1"}},
	}
	return view
}

func builtInChatSession(chats ChatPages) *Session {
	invoke := func(string, api.Invocation, func(api.Result, *api.Failure)) {}
	return NewSession(Deps{Chats: chats, Invoke: invoke}, aichats.ID, waitingChatView())
}

// The page offers Allow's shortcut only where the host says the system tells a fresh press from a held key's repeat.
func TestTheChatPageOffersTheAllowShortcutOnlyWhereTheHostDoes(t *testing.T) {
	invoke := func(string, api.Invocation, func(api.Result, *api.Failure)) {}
	for _, keyboard := range []bool{false, true} {
		s := NewSession(Deps{Chats: &approvalChats{}, Invoke: invoke, KeyboardAllow: keyboard}, aichats.ID, waitingChatView())
		if got := s.chatSpec().KeyboardAllow; got != keyboard {
			t.Fatalf("the page's keyboard Allow = %v; the host offers %v", got, keyboard)
		}
	}
}

// The page's Allow answers exactly the question whose token its transcript row showed.
func TestTheChatPageAllowsTheCallItShows(t *testing.T) {
	chats := &approvalChats{pending: chat.Approval{ChatID: "c1", Turn: 1, CallID: "d1", Token: "q1"}, waiting: true}
	s := builtInChatSession(chats)
	spec := s.chatSpec()
	spec.Allow(&fakeHost{}, "q1")
	if len(chats.approved) != 1 || !sameApproval(chats.approved[0], chats.pending) {
		t.Fatalf("approved %+v; want the shown call", chats.approved)
	}
}

// An Allow with a token the store never issued for its question, or with the shown question's token after the store
// moved on to another question of the same call ID, is refused and nothing is allowed.
func TestAStaleOrMismatchedApprovalTokenIsRefused(t *testing.T) {
	chats := &approvalChats{pending: chat.Approval{ChatID: "c1", Turn: 1, CallID: "d1", Token: "q1"}, waiting: true}
	s := builtInChatSession(chats)
	spec := s.chatSpec()
	host := &fakeHost{}
	spec.Allow(host, "q0")
	chats.pending = chat.Approval{ChatID: "c1", Turn: 2, CallID: "d1", Token: "q2"}
	spec.Allow(host, "q1")
	if len(chats.approved) != 0 {
		t.Fatalf("approved %+v; want nothing", chats.approved)
	}
	if len(host.toasts) != 2 || host.toasts[0] != errCallNoLongerWaits {
		t.Fatalf("toasts = %q; want each refused Allow told", host.toasts)
	}
}

// A store that waits on another question than the transcript shows allows nothing with the shown row's token.
func TestATranscriptBehindTheStoreAllowsNothing(t *testing.T) {
	chats := &approvalChats{pending: chat.Approval{ChatID: "c1", Turn: 1, CallID: "d9", Token: "q9"}, waiting: true}
	s := builtInChatSession(chats)
	s.chatSpec().Allow(&fakeHost{}, "q1")
	if len(chats.approved) != 0 {
		t.Fatalf("approved %+v while the store waited on another call", chats.approved)
	}
}

// Show Full Request and Allow are checked against the store: once the question timed out there, the page's stale
// transcript opens no reader and allows nothing.
func TestAQuestionThatTimedOutInTheStoreOpensNoReader(t *testing.T) {
	chats := &approvalChats{pending: chat.Approval{ChatID: "c1", Turn: 1, CallID: "d1", Token: "q1"}, waiting: true}
	s := builtInChatSession(chats)
	spec := s.chatSpec()
	if !spec.QuestionWaits("q1") || spec.QuestionWaits("q0") {
		t.Fatal("the page does not read the store's waiting question")
	}
	chats.waiting = false
	if spec.QuestionWaits("q1") {
		t.Fatal("a question that timed out in the store still waits for the page")
	}
	spec.Allow(&fakeHost{}, "q1")
	if len(chats.approved) != 0 {
		t.Fatalf("approved %+v after the question timed out", chats.approved)
	}
}

// No extension can allow a tool call: an allow action is refused for every extension, the built-in included, and an
// empty continue reaches nothing in the store. A refusal still reaches it.
func TestExtensionsCannotAllowAToolCall(t *testing.T) {
	for _, extension := range []string{"acme.chat", aichats.ID} {
		chats := &approvalChats{pending: chat.Approval{ChatID: "c1", Turn: 1, CallID: "d1", Token: "q1"}, waiting: true}
		s := NewSession(Deps{Chats: chats, Invoke: func(string, api.Invocation, func(api.Result, *api.Failure)) {}}, extension, chatFixtureView())
		host := &fakeHost{}
		s.chatOperation(api.Action{Kind: api.ActionChat, Op: api.ChatAllow, Chat: &api.ChatAction{ChatID: "c1", CallID: "d1"}}, "Allow", false).Run(host)
		s.chatOperation(api.Action{Kind: api.ActionChat, Op: api.ChatContinue, Chat: &api.ChatAction{ChatID: "c1"}}, "Continue", false).Run(host)
		s.chatOperation(api.Action{Kind: api.ActionChat, Op: api.ChatRefuse, Chat: &api.ChatAction{ChatID: "c1", CallID: "d1"}}, "Refuse", false).Run(host)
		if len(chats.approved) != 0 || len(chats.sent) != 0 {
			t.Fatalf("%s: approved %+v and sent %q; want neither", extension, chats.approved, chats.sent)
		}
		if len(chats.refused) != 1 || len(host.toasts) != 1 || host.toasts[0] != errExtensionsCannotAllow {
			t.Fatalf("%s: refused %q with toasts %q", extension, chats.refused, host.toasts)
		}
	}
}

// An extension's own chat view gets no host Allow, whatever its transcript shows.
func TestAnExtensionsChatViewOffersNoHostAllow(t *testing.T) {
	chats := &approvalChats{pending: chat.Approval{ChatID: "c1", Turn: 1, CallID: "d1", Token: "q1"}, waiting: true}
	s := NewSession(Deps{Chats: chats, Invoke: func(string, api.Invocation, func(api.Result, *api.Failure)) {}}, "acme.chat", waitingChatView())
	if s.chatSpec().Allow != nil {
		t.Fatal("an extension's chat view offered the host's Allow")
	}
}
