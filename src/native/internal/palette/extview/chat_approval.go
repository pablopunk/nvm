package extview

import (
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/aichats"
	"github.com/pablopunk/nvm/native/internal/search"
)

// errExtensionsCannotAllow is the toast of an extension's allow action: allowing an AI tool call is the host's alone.
const errExtensionsCannotAllow = "Only the chat's own Allow can allow a tool call."

// errCallNoLongerWaits is the toast of an Allow whose call is not the one that waits any more.
const errCallNoLongerWaits = "That tool call is no longer waiting."

// shownApproval binds the transcript on screen to the call the store waits on: the chat, the turn and the call. It is
// taken once per view the session shows, when the page first draws it, so a call that starts waiting after the user saw the transcript, in this turn
// or the next, is never the one an Allow answers.
type shownApproval struct {
	revision uint64
	approval chat.Approval
	bound    bool
}

// allowsShownCalls reports whether the page offers the host's Allow: only the built-in chat page, over the chat store.
func (s *Session) allowsShownCalls() bool {
	return s.extID == aichats.ID && s.deps.Chats != nil && s.view.Chat != nil
}

// approvalOfShownTranscript is the waiting call of the transcript the page shows, bound to its chat and turn, and whether
// the store still waits on exactly that call.
func (s *Session) approvalOfShownTranscript() (chat.Approval, bool) {
	if !s.allowsShownCalls() {
		return chat.Approval{}, false
	}
	if s.chatApproval == nil || s.chatApproval.revision != s.chatRevision {
		s.chatApproval = s.bindShownApproval()
	}
	return s.chatApproval.approval, s.chatApproval.bound
}

func (s *Session) bindShownApproval() *shownApproval {
	bound := &shownApproval{revision: s.chatRevision}
	chatID, ok := aichats.SubmitChatID(s.view.Chat.Submit)
	callID, waiting := waitingCallOf(s.view.Chat.Messages)
	if !ok || !waiting {
		return bound
	}
	pending, ok := s.deps.Chats.PendingApproval(chatID)
	if ok && pending.CallID == callID {
		bound.approval, bound.bound = pending, true
	}
	return bound
}

// allowShownCall allows callID, the waiting call the user sees, and refreshes the transcript. A call that is not the
// one the shown transcript bound, or that no longer waits, is refused with a toast and nothing runs.
func (s *Session) allowShownCall(h search.Host, callID string) {
	approval, bound := s.approvalOfShownTranscript()
	if !bound || callID == "" || approval.CallID != callID {
		h.Toast(errCallNoLongerWaits)
		return
	}
	if err := s.deps.Chats.Approve(approval); err != nil {
		h.Toast(errCallNoLongerWaits)
	}
	s.refreshChat(h, approval.ChatID)
}

// waitingCallOf is the call the transcript shows waiting for the user, and whether one waits.
func waitingCallOf(messages []api.ChatMessage) (string, bool) {
	for _, message := range messages {
		if message.Tool != nil && message.Tool.Status == "waiting" {
			return message.Tool.CallID, true
		}
	}
	return "", false
}
