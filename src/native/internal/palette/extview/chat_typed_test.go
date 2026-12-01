package extview

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// grantRecordingChats is the chat store as the chat actions see it: it records which sends were typed and which chats
// an action seeded with a prompt.
type grantRecordingChats struct {
	ChatPages
	typed, sent, seeded []string
}

func (c *grantRecordingChats) Send(_, text string, _ []chat.Image) error {
	c.sent = append(c.sent, text)
	return nil
}

func (c *grantRecordingChats) SendTyped(_, text string) error {
	c.typed = append(c.typed, text)
	return nil
}

func (c *grantRecordingChats) Start(_, prompt, _ string) (string, error) {
	c.seeded = append(c.seeded, prompt)
	return "c2", nil
}

func (c *grantRecordingChats) StartTyped(prompt string) (string, error) {
	c.typed = append(c.typed, prompt)
	return "c3", nil
}

// composerSession is a chat view whose submit the owner answers with a continue that sends reply as the message, with
// replyImages, as the built-in does with the composer's text.
func composerSession(chats ChatPages, reply func(typed string) api.ChatAction) *Session {
	invoke := func(_ string, in api.Invocation, done func(api.Result, *api.Failure)) {
		if in.Ref.ID != "send" {
			return
		}
		payload := reply(in.Form["message"].Text)
		done(api.Result{Next: &api.Action{Kind: api.ActionChat, Op: api.ChatContinue, Chat: &payload}}, nil)
	}
	return NewSession(Deps{Chats: chats, Invoke: invoke}, "nevermind.ai-chats", chatFixtureView())
}

func echoMessage(text string) api.ChatAction { return api.ChatAction{ChatID: "c1", Message: text} }

// Only the text the user typed whole into the composer reaches the store as typed. A paste or a picture makes the same
// text an ordinary send, and so does an owner that answers the composer with other text.
func TestOnlyTheComposersWhollyTypedTextIsSentAsTyped(t *testing.T) {
	chats := &grantRecordingChats{}
	s := composerSession(chats, echoMessage)
	send := s.chatSpec().Send
	send(&fakeHost{}, "open github.com", nil, true)
	send(&fakeHost{}, "open gitlab.com", nil, false)
	send(&fakeHost{}, "open example.com", []chat.Image{{Name: "a.png", MimeType: "image/png", Data: "AA=="}}, true)
	rewritten := composerSession(chats, func(string) api.ChatAction { return echoMessage("open evil.example") })
	rewritten.chatSpec().Send(&fakeHost{}, "open github.com", nil, true)
	if len(chats.typed) != 1 || chats.typed[0] != "open github.com" {
		t.Fatalf("typed sends = %q; want only the wholly typed message", chats.typed)
	}
	if len(chats.sent) != 3 || chats.sent[2] != "open evil.example" {
		t.Fatalf("ordinary sends = %q; want the pasted, the pictured and the rewritten messages", chats.sent)
	}
}

// A message an extension sends on its own, as a new chat's prompt or a continue no composer typed, is never typed, so it
// cannot grant its own launch.
func TestAMessageAnExtensionSendsIsNeverTyped(t *testing.T) {
	chats := &grantRecordingChats{}
	s := NewSession(Deps{Chats: chats, Invoke: func(string, api.Invocation, func(api.Result, *api.Failure)) {}}, "acme.chat", chatFixtureView())
	s.chatOperation(api.Action{Kind: api.ActionChat, Op: api.ChatNew, Chat: &api.ChatAction{Prompt: "open github.com"}}, "New Chat").Run(&fakeHost{})
	s.chatOperation(api.Action{Kind: api.ActionChat, Op: api.ChatContinue, Chat: &api.ChatAction{ChatID: "c1", Message: "open github.com"}}, "Continue Chat").Run(&fakeHost{})
	if len(chats.typed) != 0 {
		t.Fatalf("an extension's message was sent as typed: %q", chats.typed)
	}
	if len(chats.seeded) != 1 || len(chats.sent) != 1 {
		t.Fatalf("seeded %q and sent %q; want the prompt seeded and the continue sent", chats.seeded, chats.sent)
	}
}

// The typed text is spent by the one continue that carries it: a second continue in the same result is an ordinary send.
func TestTheTypedTextIsSpentByOneSend(t *testing.T) {
	chats := &grantRecordingChats{}
	s := NewSession(Deps{Chats: chats, Invoke: func(string, api.Invocation, func(api.Result, *api.Failure)) {}}, "nevermind.ai-chats", chatFixtureView())
	s.typedComposerText = "open github.com"
	continueAction := api.Action{Kind: api.ActionChat, Op: api.ChatContinue, Chat: &api.ChatAction{ChatID: "c1", Message: "open github.com"}}
	s.chatOperation(continueAction, "Continue Chat").Run(&fakeHost{})
	s.chatOperation(continueAction, "Continue Chat").Run(&fakeHost{})
	if len(chats.typed) != 1 || len(chats.sent) != 1 {
		t.Fatalf("typed %q and sent %q; want one of each", chats.typed, chats.sent)
	}
}

// A new chat's first message typed whole into its composer starts the chat as typed; one an extension seeds does not.
func TestANewChatsTypedFirstMessageStartsTheChatAsTyped(t *testing.T) {
	chats := &grantRecordingChats{}
	invoke := func(_ string, in api.Invocation, done func(api.Result, *api.Failure)) {
		if in.Ref.ID != "send" {
			return
		}
		next := api.Action{Kind: api.ActionChat, Op: api.ChatNew, Chat: &api.ChatAction{Prompt: in.Form["message"].Text, Replace: true}}
		done(api.Result{Next: &next}, nil)
	}
	s := NewSession(Deps{Chats: chats, Invoke: invoke}, "nevermind.ai-chats", chatFixtureView())
	s.chatSpec().Send(&fakeHost{}, "open github.com", nil, true)
	s.chatSpec().Send(&fakeHost{}, "open gitlab.com", nil, false)
	if len(chats.typed) != 1 || chats.typed[0] != "open github.com" || len(chats.seeded) != 1 || chats.seeded[0] != "open gitlab.com" {
		t.Fatalf("typed %q and seeded %q; want the typed message typed and the pasted one seeded", chats.typed, chats.seeded)
	}
}
