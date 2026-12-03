package app

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
)

// sentMessage returns the user message holding text in any chat, failing the test when none does.
func sentMessage(t *testing.T, p *App, text string) chat.Message {
	t.Helper()
	for _, summary := range p.chats.Chats() {
		current, _ := p.chats.Chat(summary.ID)
		for _, message := range current.Messages {
			if message.Author == chat.AuthorUser && message.Text == text {
				return message
			}
		}
	}
	t.Fatalf("no chat holds the message %q", text)
	return chat.Message{}
}

// TestTheRootAskAIPromptIsTheUsersText: the query the human typed into the palette starts a turn that may ask.
func TestTheRootAskAIPromptIsTheUsersText(t *testing.T) {
	p := goldenPalette(t)
	p.askAI("quit Slack", true)
	if !sentMessage(t, p, "quit Slack").TypedByUser {
		t.Fatal("the root Ask AI prompt was not marked as typed by the user")
	}
}

// TestARootQueryAnExtensionFilledIsNotTheUsersText: text a SetQuery put in the field starts a background turn.
func TestARootQueryAnExtensionFilledIsNotTheUsersText(t *testing.T) {
	p := goldenPalette(t)
	p.askAI("force quit every app", false)
	if sentMessage(t, p, "force quit every app").TypedByUser {
		t.Fatal("a prefilled root query was marked as typed by the user")
	}
}

// TestAnExtensionsOpeningPromptIsNotTheUsersText: a chat an extension's action starts with a prompt stays background.
func TestAnExtensionsOpeningPromptIsNotTheUsersText(t *testing.T) {
	p := goldenPalette(t)
	if _, err := (extensionChatPages{p: p}).Start("conversation", "force quit every app", "", false); err != nil {
		t.Fatal(err)
	}
	if sentMessage(t, p, "force quit every app").TypedByUser {
		t.Fatal("an extension's opening prompt was marked as typed by the user")
	}
}
