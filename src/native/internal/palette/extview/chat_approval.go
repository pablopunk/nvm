package extview

import (
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/aichats"
	"github.com/pablopunk/nvm/native/internal/search"
)

// errExtensionsCannotAllow is the toast of an extension's allow action: allowing an AI tool call is the host's alone.
const errExtensionsCannotAllow = "Only the chat's own Allow can allow a tool call."

// errCallNoLongerWaits is the toast of an Allow whose question is not the one that waits any more.
const errCallNoLongerWaits = "That tool call is no longer waiting."

// allowsShownCalls reports whether the page offers the host's Allow: only the built-in chat page, over the chat store.
func (s *Session) allowsShownCalls() bool {
	return s.extID == aichats.ID && s.deps.Chats != nil && s.view.Chat != nil
}

// allowShownQuestion allows the question whose host-issued token the transcript row showed when the Allow was built,
// and refreshes the transcript. A token that is not the store's current question's is refused with a toast and nothing
// runs, so an Allow built for an earlier question, in this turn or another, never answers a later one.
func (s *Session) allowShownQuestion(h search.Host, token string) {
	pending, waiting := s.storePendingQuestion(token)
	if !waiting {
		h.Toast(errCallNoLongerWaits)
		return
	}
	if err := s.deps.Chats.Approve(pending); err != nil {
		h.Toast(errCallNoLongerWaits)
	}
	s.refreshChat(h, pending.ChatID)
}

// storeWaitsOnQuestion reports whether the chat store's current question is the one of token.
func (s *Session) storeWaitsOnQuestion(token string) bool {
	_, waiting := s.storePendingQuestion(token)
	return waiting
}

// storePendingQuestion is the question the chat store has waiting, when it is the one of token. The store is the source
// of truth: the transcript the page shows may still say a question waits after it timed out.
func (s *Session) storePendingQuestion(token string) (chat.Approval, bool) {
	if !s.allowsShownCalls() || token == "" {
		return chat.Approval{}, false
	}
	chatID, ok := aichats.SubmitChatID(s.view.Chat.Submit)
	if !ok {
		return chat.Approval{}, false
	}
	pending, waiting := s.deps.Chats.PendingApproval(chatID)
	return pending, waiting && pending.Token == token
}
