package extview

import (
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/builtins/aichats"
	"github.com/pablopunk/nvm/native/internal/search"
)

// Kinds of chat a chat action starts. They are the kinds the chat store keeps.
const (
	kindConversation = "conversation"
	kindBuilder      = "builder"
)

// chatOperation runs a chat action on the host: the chat store takes the sends, stops, tier changes, removals, new chats
// and refusals of tool calls, and the built-in that owns the chat views shows the chat that results. A failed store call
// is a toast; the transcript it came from stays and refreshes in place. No extension action allows a tool call, and an
// empty continue sends nothing: only the chat page's own Allow answers yes.
//
// byUser says the user chose the action in the built-in chat page's own menu: an Ask Again or a Retry it carries starts
// the user's turn. A follow-up or another extension's action is background.
func (s *Session) chatOperation(action api.Action, title string, byUser bool) search.Action {
	payload := *action.Chat
	switch action.Op {
	case api.ChatNew:
		if payload.Context != nil && api.IsBuiltInID(s.extID) {
			return s.startChatAbout(title, payload)
		}
		return s.startChat(title, kindConversation, payload.Prompt, "", payload.Replace, payload.TypedByUser)
	case api.ChatContinue:
		if payload.Message == "" && len(payload.Images) == 0 && len(payload.Files) == 0 {
			return search.Action{Title: title, Dismiss: search.DismissNever, Run: func(search.Host) {}}
		}
		return s.chatStep(title, payload.ChatID, func() error {
			attached := chat.Attachments{Images: chatImages(payload.Images), Files: chat.FilesFromAPI(payload.Files)}
			err := s.deps.Chats.Send(payload.ChatID, payload.Message, attached, payload.TypedByUser)
			s.settleSend(err != nil)
			return err
		})
	case api.ChatAgain:
		return s.chatStep(title, payload.ChatID, func() error { return s.deps.Chats.Regenerate(payload.ChatID, byUser) })
	case api.ChatAllow:
		return search.Action{Title: title, Dismiss: search.DismissNever, Run: func(h search.Host) { h.Toast(errExtensionsCannotAllow) }}
	case api.ChatRefuse:
		return s.chatStep(title, payload.ChatID, func() error { return s.deps.Chats.Refuse(payload.ChatID, payload.CallID) })
	case api.ChatStop:
		return s.chatStep(title, payload.ChatID, func() error {
			s.deps.Chats.Stop(payload.ChatID)
			return nil
		})
	case api.ChatTier:
		return s.chatStep(title, payload.ChatID, func() error { return s.deps.Chats.SetTier(payload.ChatID, chatTier(payload.Tier)) })
	case api.ChatRemove:
		return s.removeChat(title, payload.ChatID)
	case api.ChatRetry:
		return s.retryMessage(title, payload.ChatID, payload.Index, byUser)
	}
	return search.Action{Title: title, Dismiss: search.DismissNever, Run: func(h search.Host) { s.openChat(h, payload.ChatID, false) }}
}

// chatStep runs one store call on a chat and refreshes its transcript: a failure is a toast and the transcript stays as it was.
func (s *Session) chatStep(title, id string, step func() error) search.Action {
	return search.Action{Title: title, Dismiss: search.DismissNever, Run: func(h search.Host) {
		if err := step(); err != nil {
			h.Toast(err.Error())
			return
		}
		s.refreshChat(h, id)
	}}
}

// refreshChat asks the built-in for the transcript of the chat with id as it is now, and shows it in place of the one
// the palette holds, so the messages, the tier and the actions follow the store. A chat that starts answering, such as an
// idle one the user just sent to, starts its refresh ticks here. It starts a new refresh generation, so a periodic
// refresh that began before the action, and lands after it, cannot put back the transcript the action replaced.
func (s *Session) refreshChat(h search.Host, id string) {
	s.cancelInFlightRefresh()
	s.refreshGeneration++
	generation := s.refreshGeneration
	s.deps.Invoke(aichats.ID, api.Invocation{Ref: aichats.RefreshChatRef(id)}, func(result api.Result, failure *api.Failure) {
		if generation != s.refreshGeneration {
			return
		}
		if failure == nil && result.View != nil && result.View.Kind == api.ViewChat {
			s.takeRefreshedViewWhole(result.View)
		}
		h.Refresh()
	})
}

// builderOperation runs an AI builder action of a built-in extension: a builder chat starts or opens, the AI Chats list
// shows, the review of an extension opens, and a removal is a toast when the store refuses it.
func (s *Session) builderOperation(action api.Action, title string) search.Action {
	payload := *action.Builder
	switch action.Op {
	case api.BuilderStart:
		return s.startChat(title, kindBuilder, payload.Prompt, "", false, false)
	case api.BuilderTweak:
		return s.startChat(title, kindBuilder, "", payload.ExtensionID, false, false)
	case api.BuilderList:
		return search.Action{Title: title, Dismiss: search.DismissNever, Run: func(h search.Host) { s.runBuiltIn(h, aichats.HistoryRef(), false) }}
	case api.BuilderReview:
		return search.Action{Title: title, Dismiss: search.DismissNever, Run: func(h search.Host) { s.reviewExtension(h, payload.ExtensionID) }}
	case api.BuilderRemove:
		return s.removeChat(title, payload.ChatID)
	}
	return search.Action{Title: title, Dismiss: search.DismissNever, Run: func(h search.Host) { s.openChat(h, payload.ChatID, false) }}
}

// reviewExtension pushes the review of the extension, or says it is gone when the host has no review for it.
func (s *Session) reviewExtension(h search.Host, extension string) {
	if s.deps.Review == nil {
		h.Toast(unavailableMessage)
		return
	}
	view := s.deps.Review(extension)
	if view == nil {
		h.Toast("This extension is not installed any more.")
		return
	}
	h.Push(view)
}

// startChat starts a chat of kind and shows it. The new chat replaces the page it runs from when replace is set.
func (s *Session) startChat(title, kind, prompt, extension string, replace, typedByUser bool) search.Action {
	return search.Action{Title: title, Dismiss: search.DismissNever, Run: func(h search.Host) {
		id, err := s.deps.Chats.Start(kind, prompt, extension, typedByUser)
		if err != nil {
			h.Toast(err.Error())
			return
		}
		s.openChat(h, id, replace)
	}}
}

// startChatAbout starts a chat about what the user looks at, which only a built-in extension may ask for. The chat opens
// once the capture is done; what could not be attached, or why nothing was captured, is a toast.
func (s *Session) startChatAbout(title string, payload api.ChatAction) search.Action {
	return search.Action{Title: title, Dismiss: search.DismissNever, Run: func(h search.Host) {
		starter, ok := s.deps.Chats.(ContextChats)
		if !ok {
			h.Toast(unavailableMessage)
			return
		}
		starter.StartAbout(payload.Prompt, *payload.Context, false, func(id string, notes []string, err error) {
			if err != nil {
				h.Toast(err.Error())
				return
			}
			s.openChat(h, id, payload.Replace)
			if len(notes) > 0 {
				h.Toast(notes[0])
			}
		})
	}}
}

// removeChat removes the chat with id; a refusal is a toast, and success refreshes the page it runs from.
func (s *Session) removeChat(title, id string) search.Action {
	return search.Action{Title: title, Dismiss: search.DismissNever, Run: func(h search.Host) {
		if err := s.deps.Chats.Remove(id); err != nil {
			h.Toast(err.Error())
			return
		}
		s.itemsRevision++
		s.loading = false
		if s.view.Refresh != nil && s.view.Refresh.Ref != nil {
			s.refreshAfterMutation()
		} else if s.view.Source != nil {
			s.reload()
		} else {
			h.Refresh()
		}
	}}
}

// openChat shows the transcript of the chat with id, as the built-in draws it.
func (s *Session) openChat(h search.Host, id string, replace bool) {
	s.runBuiltIn(h, aichats.OpenChatRef(id), replace)
}

// runBuiltIn runs one action of the built-in extension and shows the view it returns. The run is asynchronous, so a
// built-in that reads the chat store never waits on the UI thread it runs on. The view replaces the page it runs from
// when replace is set.
func (s *Session) runBuiltIn(h search.Host, ref api.ActionRef, replace bool) {
	if s.deps.Invoke == nil {
		h.Toast(unavailableMessage)
		return
	}
	s.deps.Invoke(aichats.ID, api.Invocation{Ref: ref}, func(result api.Result, failure *api.Failure) {
		if replace {
			result.Navigation = api.NavReplace
		}
		s.finish(h, aichats.ID, "", result, failure)
	})
}

// settleSend ends the composer's last send: a failed one gives the composer its message back, once.
func (s *Session) settleSend(failed bool) {
	restore := s.sendFailed
	s.sendFailed = nil
	if failed && restore != nil {
		restore()
	}
}

// settleFailedSubmit gives the composer its message back when the owner's submit itself failed.
func (s *Session) settleFailedSubmit(failed bool) {
	if failed {
		s.settleSend(true)
	}
}
