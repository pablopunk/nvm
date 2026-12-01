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

// takeTypedComposerText reports whether a continue action sends exactly the text the user just typed into this
// session's composer, and spends that text, so only one send can carry it. A continue an extension starts on its own,
// one with pictures, or one whose text differs from what was typed, is not typed.
func (s *Session) takeTypedComposerText(payload api.ChatAction) bool {
	typed := s.typedComposerText
	s.typedComposerText = ""
	return typed != "" && payload.Message == typed && len(payload.Images) == 0
}
