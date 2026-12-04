package chat

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/ext/effects"
)

// SendTypedByUser is SendWithImages for text the human typed into the chat's composer. Only such a turn is the user's:
// a desktop effect a tool reaches from it may ask the user. A turn any other path starts, such as an extension's chat
// action, a prompt sent with a new chat, a regenerate or a retry, is background, and such an effect is refused there.
func (s *Service) SendTypedByUser(id, text string, images []Image) error {
	return s.send(id, text, Attachments{Images: images}, true)
}

// turnContext is the context a turn runs under: marked as the user's only for text the human typed.
func turnContext(typedByUser bool) context.Context {
	if typedByUser {
		return effects.WithUserPresence(context.Background())
	}
	return context.Background()
}
