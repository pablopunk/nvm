package chat

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pablopunk/nvm/native/internal/backend"
)

// Tier is the model tier a chat uses. The backend maps it to the account's active route.
type Tier string

// The tiers. Fast is the default for a conversation; smart is the default for a chat started to write an extension.
const (
	TierFast  Tier = backend.RoleFast
	TierSmart Tier = backend.RoleSmart
)

// Kind separates the user's conversations from the chats commands run on their own.
type Kind string

// The chat kinds. A conversation can do everything, writing an extension included, and is bound to the extension it
// writes. A proofread is the chat behind Fix Selected Text with AI; it is never listed in the history.
const (
	KindConversation Kind = "conversation"
	KindProofread    Kind = "proofread"
	// kindBuilder is the kind older builds gave a chat started to write an extension. The store reads it as a
	// conversation that builds, which keeps its binding.
	kindBuilder Kind = "builder"
)

// Listed reports whether a chat of kind appears in the AI Chats list and the root's continue rows. A proofread is the
// work of one command, so the desktop app never lists it either.
func Listed(kind Kind) bool {
	return kind == KindConversation
}

// Author says who wrote a message. Notices are in the transcript so that a refusal stays visible after a restart, and a
// tool entry is one call the assistant made, shown as an activity row.
type Author string

// The message authors.
const (
	AuthorUser      Author = "user"
	AuthorAssistant Author = "assistant"
	AuthorNotice    Author = "notice"
	AuthorTool      Author = "tool"
)

// Status is where a message stands. Only a streaming message accepts text. Tool entries use the running, awaiting
// and end statuses.
type Status string

// The message statuses.
const (
	StatusStreaming Status = "streaming"
	StatusComplete  Status = "complete"
	StatusStopped   Status = "stopped"
	StatusRunning   Status = "running"
	StatusAwaiting  Status = "awaiting"
	StatusFailed    Status = "failed"
	StatusRefused   Status = "refused"
	StatusCancelled Status = "cancelled"
)

// ToolRun describes one tool call in the transcript: what it is for, its arguments in short form, and the line that
// says how it ended. The text of its message is the result the model read.
type ToolRun struct {
	CallID string `json:"callId"`
	// ParentID is the call this row is nested under: a program's actions show under the program row. Empty for a call
	// the model made.
	ParentID string `json:"parentId,omitempty"`
	Name     string `json:"name"`
	Label    string `json:"label"`
	Input    string `json:"input,omitempty"`
	Outcome  string `json:"outcome,omitempty"`
	// ApprovalToken is the host-issued token of the question this row waits on, unique to that question. Only the
	// host's Allow presents it back, and it is never saved: a question does not outlive the app.
	ApprovalToken string `json:"-"`
	// AllowScopes are the lasting answers the waiting question offers besides allowing once, such as "always". They are
	// host data, live only while the question waits.
	AllowScopes []string `json:"-"`
}

// Message is one entry of a transcript. Notice is set for AuthorNotice messages only. Calls are the tool calls an
// assistant message ended with; Tool describes a tool entry, which is one call shown as an activity row.
type Message struct {
	Author Author             `json:"author"`
	Text   string             `json:"text"`
	Status Status             `json:"status"`
	Notice *Notice            `json:"notice,omitempty"`
	Calls  []backend.ToolCall `json:"calls,omitempty"`
	Tool   *ToolRun           `json:"tool,omitempty"`
	Images []Image            `json:"images,omitempty"`
	// Files are files a user message attached by path; the model reads them with its file tools.
	Files []File `json:"files,omitempty"`
	// Snippets are text the host captured and attached to a user message, such as the selection it asks about.
	Snippets []Snippet `json:"snippets,omitempty"`
	// Reasoning is the model's reasoning for this reply, kept up to MaxReasoningBytes. The palette shows it collapsed.
	Reasoning string `json:"reasoning,omitempty"`
	// Private marks a message a private turn added or changed after it read private data. The open chat shows it whole
	// until the chat's next turn starts; what is saved, replayed, forked, copied or exported is its durable form (see DurableMessages).
	Private bool      `json:"private,omitempty"`
	At      time.Time `json:"at"`
	// TypedByUser is live-only: the human typed this user message into the palette or the chat composer, so the turn it
	// started was the user's. It is never saved, so a reloaded, regenerated or forked chat never counts as typed.
	TypedByUser bool `json:"-"`
}

// Chat is one conversation: its kind and tier, its transcript and when it was last changed. A conversation that wrote or
// edits an extension names it in Extension; that binding is the chat's ownership of the extension.
type Chat struct {
	ID        string `json:"id"`
	Kind      Kind   `json:"kind"`
	Title     string `json:"title"`
	Tier      Tier   `json:"tier"`
	Extension string `json:"extension,omitempty"`
	// Builds marks a conversation the user started to write an extension, from Create Extension or Automate: its
	// instruction carries the builder's guide from the first turn, before it is bound to what it writes.
	Builds    bool      `json:"builds,omitempty"`
	Messages  []Message `json:"messages"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// WritesExtension reports whether the chat's instruction carries the builder's guide: it was started to write an
// extension, or it is bound to the one it wrote.
func (c Chat) WritesExtension() bool {
	return c.Builds || c.Extension != ""
}

// MaxReasoningBytes bounds the reasoning a reply keeps. The rest of a longer reasoning is dropped, never shown.
const MaxReasoningBytes = 64 << 10

// titleRunes bounds a title, the first line of the first message.
const titleRunes = 60

// TitleFor returns the title a chat takes from its first message: the first line, cut to titleRunes.
func TitleFor(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	line = strings.Join(strings.Fields(line), " ")
	if utf8.RuneCountInString(line) <= titleRunes {
		return line
	}
	return string([]rune(line)[:titleRunes-1]) + "…"
}

// LastReply returns the text of the most recent assistant message, and whether there is one.
func LastReply(chat Chat) (string, bool) {
	for i := len(chat.Messages) - 1; i >= 0; i-- {
		if chat.Messages[i].Author == AuthorAssistant {
			return chat.Messages[i].Text, true
		}
	}
	return "", false
}

// Busy reports whether the chat has a message that is still streaming.
func Busy(chat Chat) bool {
	for _, message := range chat.Messages {
		if message.Status == StatusStreaming {
			return true
		}
	}
	return false
}

// AwaitingAnswer reports whether a tool call of the chat waits for the user's answer, as the transcript shows it.
func AwaitingAnswer(chat Chat) bool {
	return MessagesAwaitAnswer(chat.Messages)
}

// MessagesAwaitAnswer reports whether a tool call among messages waits for the user's answer.
func MessagesAwaitAnswer(messages []Message) bool {
	for _, message := range messages {
		if message.Author == AuthorTool && message.Status == StatusAwaiting {
			return true
		}
	}
	return false
}
