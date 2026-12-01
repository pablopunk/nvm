package services

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// privateChatCanary is a private turn's live reply, which only GetLive returns.
const privateChatCanary = "canary-9c2e-live-private-turn"

// splitChats returns the durable form from Get and the live content from GetLive.
type splitChats struct{}

func (splitChats) List() []api.ChatSummary { return nil }

func (splitChats) Get(string) (api.ChatDetail, bool) {
	return api.ChatDetail{Messages: []api.ChatMessage{{Role: "assistant", Content: api.PrivateChatContentStub, Private: true}}}, true
}

func (splitChats) GetLive(string) (api.ChatDetail, bool) {
	return api.ChatDetail{Messages: []api.ChatMessage{{Role: "assistant", Content: privateChatCanary, Private: true}}}, true
}

func readChat(t *testing.T, id string) string {
	t.Helper()
	h := New(Deps{Chats: splitChats{}}, manifestFor(id, api.CapabilityAI))
	args, _ := json.Marshal(protocol.AIChatGetArgs{ID: "c1"})
	reply := h.Serve(context.Background(), protocol.ServiceCall{Service: protocol.ServiceAI, Op: protocol.OpChatGet, Args: args})
	if reply.Failure != nil {
		t.Fatalf("%s: chat-get failed: %+v", id, reply.Failure)
	}
	return string(reply.Data)
}

// An extension's chat read gets a private turn's stubs; the built-in that draws the host's open chat reads it live.
func TestOnlyTheHostsChatViewReadsAPrivateTurnLive(t *testing.T) {
	for _, id := range []string{"acme.reader", "nevermind.notes"} {
		if data := readChat(t, id); strings.Contains(data, privateChatCanary) {
			t.Fatalf("%s read the private turn: %s", id, data)
		}
	}
	if data := readChat(t, api.ChatViewExtensionID); !strings.Contains(data, privateChatCanary) {
		t.Fatalf("the host's chat view read %s, want the live turn", data)
	}
}
