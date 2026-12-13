package app

import (
	"errors"
	"log"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// extensionChats reads the host's chats for the extensions that hold the ai capability.
type extensionChats struct {
	p *App
}

// List returns the chats, in the order the chat store keeps them.
func (c extensionChats) List() []api.ChatSummary {
	var out []api.ChatSummary
	c.p.onChatsThread(func() {
		if c.p.chats == nil {
			return
		}
		records := c.p.chats.Chats()
		out = make([]api.ChatSummary, 0, len(records))
		for _, record := range records {
			out = append(out, chatSummary(record, c.p.chats.Busy(record.ID)))
		}
	})
	return out
}

// Get returns one chat with its transcript as every extension but the host's chat view reads it: a private turn's
// content as stubs, live or settled, and every tool row as its name and status alone (see extensionFacingMessages).
func (c extensionChats) Get(chatID string) (api.ChatDetail, bool) {
	return c.detail(chatID, extensionFacingMessages)
}

// GetLive is the chat whole, a private turn's live content and its tool rows included, for the host's own chat view.
func (c extensionChats) GetLive(chatID string) (api.ChatDetail, bool) {
	detail, found := c.detail(chatID, hostChatViewMessages)
	if found {
		c.p.contextHeld.attach(&detail)
	}
	return detail, found
}

// detail is the chat with id, its messages in the form shown gives them.
func (c extensionChats) detail(chatID string, shown func([]chat.Message) []api.ChatMessage) (api.ChatDetail, bool) {
	var detail api.ChatDetail
	found := false
	c.p.onChatsThread(func() {
		if c.p.chats == nil {
			return
		}
		record, ok := c.p.chats.Chat(chatID)
		if !ok {
			return
		}
		detail, found = api.ChatDetail{ChatSummary: chatSummary(record, c.p.chats.Busy(chatID)), Messages: shown(record.Messages)}, true
	})
	return detail, found
}

// onChatsThread runs read on the UI thread, where the chat cache lives, and waits until it has run. Extension services
// call the chat reads from their own goroutines.
func (p *App) onChatsThread(read func()) {
	done := make(chan struct{})
	p.onUI(func() {
		read()
		close(done)
	})
	<-done
}

// extensionChatPages is the chat store as the chat actions of extensions use it. The built-in shows the chats it starts.
type extensionChatPages struct {
	p *App
}

// Start creates a chat of kind, bound to extension when it is not empty, and sends prompt first when it is not empty. An
// extension has one chat, so an extension that has one gets that chat back. It returns the chat's ID.
func (c extensionChatPages) Start(kind, prompt, extension string, typedByUser bool) (string, error) {
	if c.p.chats == nil {
		return "", errChatsUnavailable
	}
	if owners := c.p.chats.Owners(extension); extension != "" && len(owners) > 0 {
		return c.openOwner(owners[0].ID, prompt, typedByUser), nil
	}
	chatKind, tier := startedChatKind(kind)
	record, err := c.p.chats.NewChat(chatKind, tier)
	if err != nil {
		return "", err
	}
	if kind == apiKindBuilder {
		if err := c.p.chats.StartBuilding(record.ID); err != nil {
			log.Println("chat: could not mark the chat as building:", err)
		}
	}
	if extension != "" {
		if err := c.p.chats.Bind(record.ID, extension); err != nil {
			log.Println("chat: could not bind the chat to its extension:", err)
		}
		if err := c.p.chats.Retitle(record.ID, tweakChatTitle(c.p.extensionTitle(extension))); err != nil {
			log.Println("chat: could not title the chat:", err)
		}
	}
	if prompt != "" {
		c.sendPrompt(record.ID, prompt, typedByUser)
	}
	return record.ID, nil
}

// openOwner returns the chat that owns an extension, after sending prompt to it when there is one.
func (c extensionChatPages) openOwner(chatID, prompt string, typedByUser bool) string {
	if prompt != "" {
		c.sendPrompt(chatID, prompt, typedByUser)
	}
	return chatID
}

// sendPrompt sends a chat's first prompt on the UI thread, as the human's own text only when they typed it.
func (c extensionChatPages) sendPrompt(chatID, prompt string, typedByUser bool) {
	c.p.onUI(func() {
		if err := c.Send(chatID, prompt, chat.Attachments{}, typedByUser); err != nil {
			log.Println("chat: could not send:", err)
		}
	})
}

// tweakChatTitle names a builder chat that edits the extension titled title, as 1.x names its tweak chats.
func tweakChatTitle(title string) string {
	return "Tweak " + title
}

// apiKindBuilder is the chat kind the extension API names a chat that writes an extension with.
const apiKindBuilder = "builder"

// apiKindContext is the chat kind of a chat about what the user looks at. It is a conversation on the smart tier, the one
// that takes pictures.
const apiKindContext = "context"

// startedChatKind is the store's kind and tier of a chat a chat action starts. Every chat is a conversation; one started
// to write an extension runs on the smart tier, the others on the fast tier.
func startedChatKind(kind string) (chat.Kind, chat.Tier) {
	if kind == apiKindBuilder || kind == apiKindContext {
		return chat.KindConversation, chat.TierSmart
	}
	return chat.KindConversation, chat.TierFast
}

// Send sends text, pictures and files to the chat with id, as its composer does. Empty text with nothing attached sends
// nothing and never answers a tool call that waits: only the host's own Allow does.
func (c extensionChatPages) Send(chatID, text string, attached chat.Attachments, typedByUser bool) error {
	if c.p.chats == nil {
		return errChatsUnavailable
	}
	if text == "" && attached.Empty() {
		return nil
	}
	return c.p.chats.SendAttached(chatID, text, c.p.contextHeld.resolve(chatID, attached), typedByUser)
}

// Stop ends the reply the chat with id is streaming.
func (c extensionChatPages) Stop(chatID string) {
	if c.p.chats != nil {
		c.p.chats.Stop(chatID)
	}
}

// SetTier changes the model tier the chat with id uses for its next reply.
func (c extensionChatPages) SetTier(chatID string, tier chat.Tier) error {
	if c.p.chats == nil {
		return errChatsUnavailable
	}
	return c.p.chats.SetTier(chatID, tier)
}

// Regenerate drops the last reply of the chat with id and asks its last question again. byUser marks the user's own
// choice in the chat page, whose turn is the user's.
func (c extensionChatPages) Regenerate(chatID string, byUser bool) error {
	if c.p.chats == nil {
		return errChatsUnavailable
	}
	if byUser {
		return c.p.chats.RegenerateByUser(chatID)
	}
	return c.p.chats.Regenerate(chatID)
}

// Refuse refuses the tool call callID the chat with id waits on.
func (c extensionChatPages) Refuse(chatID, callID string) error {
	if c.p.chats == nil {
		return errChatsUnavailable
	}
	return c.p.chats.Refuse(chatID, callID)
}

// PendingApproval is the tool call the chat with id waits on, for the host's own Allow.
func (c extensionChatPages) PendingApproval(chatID string) (chat.Approval, bool) {
	if c.p.chats == nil {
		return chat.Approval{}, false
	}
	return c.p.chats.PendingApproval(chatID)
}

// Answering reports whether a turn of the chat with id still runs.
func (c extensionChatPages) Answering(chatID string) bool {
	return c.p.chats != nil && c.p.chats.Busy(chatID)
}

// Approve allows exactly the waiting call approval names.
func (c extensionChatPages) Approve(approval chat.Approval) error {
	if c.p.chats == nil {
		return errChatsUnavailable
	}
	return c.p.chats.Approve(approval)
}

// Remove deletes the chat with id.
func (c extensionChatPages) Remove(chatID string) error {
	if c.p.chats == nil {
		return errChatsUnavailable
	}
	return c.p.chats.Delete(chatID)
}

// chatSummary is the extension's view of a chat's header, answering while a turn of it runs.
func chatSummary(record chat.Chat, answering bool) api.ChatSummary {
	return api.ChatSummary{
		Status:         chatStatus(answering),
		ID:             record.ID,
		ExtensionID:    record.Extension,
		Kind:           apiChatKind(record),
		Tier:           api.ModelTier(record.Tier),
		Title:          record.Title,
		CreatedAtMs:    record.CreatedAt.UnixMilli(),
		UpdatedAtMs:    record.UpdatedAt.UnixMilli(),
		ExtensionFiles: []string{},
	}
}

// apiChatKind is ChatSummary.Kind of a chat: builder for a conversation bound to the extension it wrote, which the chat
// pages show beside that extension, and the store's kind otherwise.
func apiChatKind(record chat.Chat) string {
	if record.Kind == chat.KindConversation && record.Extension != "" {
		return apiKindBuilder
	}
	return string(record.Kind)
}

// chatStatus is ChatSummary.Status of a chat that is answering or not.
func chatStatus(answering bool) string {
	if answering {
		return api.ChatStatusAnswering
	}
	return ""
}

// errChatsUnavailable answers a chat action when the chat store did not open.
var errChatsUnavailable = errors.New("AI chats are unavailable")

// apiChatMessage is one transcript entry as an extension reads it: its role, text, reasoning, pictures and tool row.
func apiChatMessage(message chat.Message) api.ChatMessage {
	shown := apiChatMessageShown(message)
	shown.Private = message.Private
	return shown
}

func apiChatMessageShown(message chat.Message) api.ChatMessage {
	switch message.Author {
	case chat.AuthorUser:
		return api.ChatMessage{Role: "user", Content: message.Text, Images: apiChatImages(message.Images), Files: append(chat.APIFiles(message.Files), snippetChips(message.Snippets)...)}
	case chat.AuthorTool:
		return api.ChatMessage{Role: "assistant", Tool: apiChatTool(message)}
	case chat.AuthorNotice:
		if message.Notice == nil {
			return api.ChatMessage{Role: "system"}
		}
		return api.ChatMessage{Role: "system", Title: message.Notice.Title, Content: message.Notice.Message}
	}
	return api.ChatMessage{Role: "assistant", Content: message.Text, Thinking: message.Reasoning, Streaming: message.Status == chat.StatusStreaming}
}

// apiChatImages maps the pictures of a user turn to data URLs.
func apiChatImages(images []chat.Image) []api.ChatImage {
	out := make([]api.ChatImage, 0, len(images))
	for _, image := range images {
		out = append(out, api.ChatImage{Title: image.Name, DataURL: "data:" + image.MimeType + ";base64," + image.Data})
	}
	return out
}

// apiChatTool is a tool row as an extension reads it, with the host's label and detail of the call.
func apiChatTool(message chat.Message) *api.ChatTool {
	tool := &api.ChatTool{Status: toolStatusWord(message.Status)}
	if run := message.Tool; run != nil {
		tool.Name, tool.Result, tool.CallID, tool.Label, tool.Detail = run.Name, run.Outcome, run.CallID, run.Label, run.Input
		if message.Status == chat.StatusAwaiting {
			tool.ApprovalToken = run.ApprovalToken
		}
	}
	return tool
}

// toolStatusWord is the status word a tool row carries in the API: running, waiting, failed or done.
func toolStatusWord(status chat.Status) string {
	switch status {
	case chat.StatusRunning:
		return "running"
	case chat.StatusAwaiting:
		return "waiting"
	case chat.StatusFailed:
		return "failed"
	}
	return "done"
}
