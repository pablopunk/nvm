package extview

import (
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

// typedComposerText is the composer's text when the user typed it whole, with no pictures; otherwise it is empty, and
// the message grants nothing.
func typedComposerText(text string, images []chat.Image, typed bool) string {
	if !typed || len(images) > 0 {
		return ""
	}
	return text
}

// submitComposerMessage runs the chat view's submit for the composer's message. typed is the text the user typed whole,
// or empty.
func (s *Session) submitComposerMessage(h search.Host, in api.Invocation, typed string) {
	s.submitWithTypedText(h, in, nil, typed)
}

// takeTypedComposerText reports whether a new chat's prompt or a continue's message is exactly the text the user just
// typed into this session's composer, and spends that text, so only one send can carry it. A message an extension
// sends on its own, one with pictures, or one whose text differs from what was typed, is not typed.
func (s *Session) takeTypedComposerText(message string, images []api.ChatImage) bool {
	typed := s.typedComposerText
	s.typedComposerText = ""
	return typed != "" && message == typed && len(images) == 0
}

// startTypedChat starts a conversation whose first message is the text the user typed whole into a new chat's composer,
// and shows it.
func (s *Session) startTypedChat(title, prompt string, replace bool) search.Action {
	return search.Action{Title: title, Dismiss: search.DismissNever, Run: func(h search.Host) {
		id, err := s.deps.Chats.StartTyped(prompt)
		if err != nil {
			h.Toast(err.Error())
			return
		}
		s.openChat(h, id, replace)
	}}
}
