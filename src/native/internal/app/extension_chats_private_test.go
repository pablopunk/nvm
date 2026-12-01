package app

import (
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/store"
)

// extensionChatCanary is a private turn's reply, as the chat's live cache holds it until the chat's next turn.
const extensionChatCanary = "canary-5e1b-private-reply"

// chatsWithAPrivateReply is a chat service whose cache holds a live private reply.
func chatsWithAPrivateReply(t *testing.T) *chat.Service {
	t.Helper()
	set := fake.NewSet()
	messages := []any{
		map[string]any{"author": "user", "text": "What is on my clipboard?", "status": "complete", "at": goldenNow},
		map[string]any{"author": "assistant", "text": extensionChatCanary, "reasoning": extensionChatCanary, "status": "complete", "private": true, "at": goldenNow},
	}
	set.FS.Seed(goldenData+"/chats.json", goldenEnvelope(t, map[string]any{"chats": []map[string]any{
		{"id": "c-private", "kind": "conversation", "title": "Clipboard", "tier": "fast", "messages": messages, "createdAt": goldenNow.Add(-time.Hour), "updatedAt": goldenNow},
	}}))
	st, err := store.Open(set.FS, set.Clock, goldenData)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return chat.New(chat.Options{
		Store: chat.OpenStore(st, set.Clock), Clock: set.Clock, Client: func() *backend.Client { return nil },
		Connected: func() bool { return false }, Dispatch: func(fn func()) { fn() },
	})
}

// An extension reads a private turn's live reply as stubs; only the host's own chat view reads it whole.
func TestExtensionsReadAPrivateTurnsLiveReplyAsStubs(t *testing.T) {
	reader := extensionChats{p: &App{chats: chatsWithAPrivateReply(t)}}
	stubbed, found := reader.Get("c-private")
	if !found || len(stubbed.Messages) != 2 {
		t.Fatalf("Get = %+v, %v", stubbed, found)
	}
	for _, message := range stubbed.Messages {
		if strings.Contains(message.Content+message.Thinking, extensionChatCanary) {
			t.Fatalf("an extension read the private reply: %+v", message)
		}
	}
	if reply := stubbed.Messages[1]; !reply.Private || !strings.Contains(reply.Content, "private") {
		t.Fatalf("reply = %+v, want the private stub", reply)
	}
	live, _ := reader.GetLive("c-private")
	if live.Messages[1].Content != extensionChatCanary {
		t.Fatalf("the host's chat view read %q, want the live reply", live.Messages[1].Content)
	}
}
