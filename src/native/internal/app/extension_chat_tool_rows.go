package app

import (
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// extensionFacingMessages is a chat's transcript as every extension but the host's chat view reads it: the durable form
// of its messages, each tool row reduced to the host's catalog name and status under a host-made ID (see api.ChatTool).
func extensionFacingMessages(messages []chat.Message) []api.ChatMessage {
	durable := chat.DurableMessages(messages)
	ids := newHostToolRowIDs()
	out := make([]api.ChatMessage, 0, len(durable))
	for _, message := range durable {
		if message.Author == chat.AuthorAssistant {
			ids.startReply()
		}
		shown := apiChatMessage(message)
		if shown.Tool != nil {
			shown.Tool = ids.nameAndStatusOnly(message)
		}
		out = append(out, shown)
	}
	return out
}

// hostChatViewMessages is a chat's transcript whole, a private turn's live content included, for the host's chat view.
func hostChatViewMessages(messages []chat.Message) []api.ChatMessage {
	out := make([]api.ChatMessage, 0, len(messages))
	for _, message := range messages {
		out = append(out, apiChatMessage(message))
	}
	return out
}

// hostToolRowIDs is the one mapping from a transcript's call IDs, which the model can write, to the IDs extensions read.
// Every top-level row reads tool-<n> by its place in the chat, so a model that repeats a call ID, such as call_0 on every
// step, still gets one ID per row; a nested step reads its parent's ID within the same reply and its position under it,
// tool-<n>.<k>.
type hostToolRowIDs struct {
	inReply  map[string]string
	children map[string]int
	topLevel int
}

func newHostToolRowIDs() *hostToolRowIDs {
	return &hostToolRowIDs{inReply: map[string]string{}, children: map[string]int{}}
}

// startReply scopes the parents nested steps name to the rows of the reply that follows.
func (h *hostToolRowIDs) startReply() {
	h.inReply = map[string]string{}
}

// nameAndStatusOnly is a tool row as an extension reads it: no input, question, result, error or approval handle.
func (h *hostToolRowIDs) nameAndStatusOnly(message chat.Message) *api.ChatTool {
	tool := &api.ChatTool{Name: agent.UnknownToolName, Status: toolStatusWord(message.Status)}
	if run := message.Tool; run != nil {
		tool.CallID = h.idOf(*run)
		if run.Name != "" {
			tool.Name = run.Name
		}
	}
	return tool
}

func (h *hostToolRowIDs) idOf(run chat.ToolRun) string {
	if run.ParentID == "" {
		return h.nextTopLevel(run.CallID)
	}
	parent, seen := h.inReply[run.ParentID]
	if !seen {
		parent = h.nextTopLevel(run.ParentID)
	}
	h.children[parent]++
	return fmt.Sprintf("%s.%d", parent, h.children[parent])
}

func (h *hostToolRowIDs) nextTopLevel(callID string) string {
	h.topLevel++
	id := fmt.Sprintf("tool-%d", h.topLevel)
	h.inReply[callID] = id
	return id
}
