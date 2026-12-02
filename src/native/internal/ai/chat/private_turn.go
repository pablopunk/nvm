package chat

import (
	"reflect"
	"slices"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// The stubs the saved transcript holds in place of what a private turn produced. The model and the open chat read the
// real text in that turn; later turns, forks, retries, copies and exports read the stubs.
const (
	privateResultStub = "[private result hidden]"
	privateTurnStub   = api.PrivateChatContentStub
	// privateCallArguments stands for the arguments of a call a private turn made, as the JSON object a request needs.
	privateCallArguments = `{"hidden":"` + privateTurnStub + `"}`
)

// legacyPrivateTools are the tools whose rows an older build saved whole although they hold private data. They are
// stubbed whenever a transcript is replayed or forked.
var legacyPrivateTools = map[string]bool{"read_clipboard": true}

// contextKeepingEngine is an engine that keeps a chat's context between turns, such as the pi host. Close drops that
// context, so the next turn starts again from the saved transcript.
type contextKeepingEngine interface {
	Close()
}

// forgetEngineContext drops what an engine kept of a private turn, so later turns read only its stubs.
func forgetEngineContext(engine agent.Engine) {
	if keeping, ok := engine.(contextKeepingEngine); ok {
		keeping.Close()
	}
}

// beginPrivateTurn makes the running turn of the chat private: from now to its end, every message the turn adds or
// changes is live-only. The cache keeps it whole for the open chat until the next turn; the store keeps its durable
// form.
func (s *Service) beginPrivateTurn(id string) {
	s.privateTurns[id] = true
}

// endPrivateTurn stops marking the chat's changes live-only once its private turn has settled. The open chat still
// shows what the turn said until the chat's next turn starts; everything that leaves the chat reads the stubs.
func (s *Service) endPrivateTurn(id string) {
	delete(s.privateTurns, id)
}

// withLiveOnlyChanges runs apply with every change it makes to the chat live-only, as in a private turn, so a call's
// private input is never kept, not even while the user is asked about it or after a refusal.
func (s *Service) withLiveOnlyChanges(id string, apply func()) {
	if s.privateTurns[id] {
		apply()
		return
	}
	s.privateTurns[id] = true
	defer delete(s.privateTurns, id)
	apply()
}

// forgetLiveOnlyContent replaces the live-only messages of the chat's cache with their durable form, which the store
// already holds. A new turn of the chat does it first, so the private turn's content leaves memory too.
func (s *Service) forgetLiveOnlyContent(id string) {
	index := s.cache.indexOf(id)
	if index < 0 {
		return
	}
	next := s.cache.chats[index]
	next.Messages = DurableMessages(next.Messages)
	s.cache.replace(index, next)
}

// liveOnlyChange wraps change so every message it adds or changes is marked Private.
func liveOnlyChange(change func(*Chat)) func(*Chat) {
	return func(c *Chat) {
		before := snapshotMessages(c.Messages)
		change(c)
		for i := range c.Messages {
			if i >= len(before) || !reflect.DeepEqual(before[i], c.Messages[i]) {
				c.Messages[i].Private = true
			}
		}
	}
}

// savedAs is change with the durable form of live, the cache's messages after it, as the messages the store keeps. The
// store's own messages hold the host's call IDs, which a change that finds a row by the model's ID would miss.
func savedAs(change func(*Chat), live []Message) func(*Chat) {
	return func(c *Chat) {
		change(c)
		c.Messages = DurableMessages(live)
	}
}

// snapshotMessages copies messages with their tool row and notice, which changes edit in place.
func snapshotMessages(messages []Message) []Message {
	out := slices.Clone(messages)
	for i := range out {
		if out[i].Tool != nil {
			run := *out[i].Tool
			out[i].Tool = &run
		}
		if out[i].Notice != nil {
			notice := *out[i].Notice
			out[i].Notice = &notice
		}
	}
	return out
}

// DurableMessages is messages as they may be kept, replayed, forked, copied or exported: each live-only message of a
// private turn, and each legacy row of a private tool, holds stubs and safe metadata in place of its content. The calls
// of a private turn keep the host's correlation IDs and the catalog's tool names, never the model's (see
// withHostCallMetadata).
func DurableMessages(messages []Message) []Message {
	out := make([]Message, len(messages))
	for i, message := range messages {
		out[i] = durableMessage(message)
	}
	withHostCallMetadata(out)
	return out
}

// durableMessage is message as it may be kept, but for its call IDs; see DurableMessages. A tool row keeps its tool's
// name and status.
func durableMessage(message Message) Message {
	if !message.Private && !isLegacyPrivateRow(message) {
		return message
	}
	message.Private = true
	if message.Author == AuthorTool {
		message.Text = stubOf(message.Text, privateResultStub)
	} else {
		message.Text = stubOf(message.Text, privateTurnStub)
	}
	message.Reasoning = stubOf(message.Reasoning, privateTurnStub)
	message.Calls = callsWithHiddenArguments(message.Calls)
	if message.Tool != nil {
		run := *message.Tool
		run.Input = stubOf(run.Input, privateTurnStub)
		run.Outcome = stubOf(run.Outcome, safeOutcomeOf(message.Status))
		message.Tool = &run
	}
	if message.Notice != nil {
		notice := *message.Notice
		notice.Message = stubOf(notice.Message, privateTurnStub)
		message.Notice = &notice
	}
	return message
}

func isLegacyPrivateRow(message Message) bool {
	return message.Author == AuthorTool && message.Tool != nil && legacyPrivateTools[message.Tool.Name] &&
		message.Text != "" && message.Text != privateResultStub
}

// stubOf is stub in place of a non-empty text; an empty text stays empty, so a reply with no text still reads as empty.
func stubOf(text, stub string) string {
	if text == "" {
		return ""
	}
	return stub
}

func callsWithHiddenArguments(calls []backend.ToolCall) []backend.ToolCall {
	if len(calls) == 0 {
		return calls
	}
	out := slices.Clone(calls)
	for i := range out {
		out[i].Function.Arguments = privateCallArguments
	}
	return out
}

// safeOutcomeOf is the line a private row keeps: how it ended, never what it said.
func safeOutcomeOf(status Status) string {
	switch status {
	case StatusComplete:
		return "Done"
	case StatusRefused:
		return "Refused"
	case StatusCancelled:
		return "Stopped"
	case StatusFailed:
		return privateFailureOutcome
	}
	return "Private"
}
