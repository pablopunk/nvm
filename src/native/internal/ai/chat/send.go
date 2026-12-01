package chat

import "strings"

// Send adds text as the user's message and starts a reply. Without a connected account the message is kept and a
// sign-in notice follows it, so the transcript shows what happened.
func (s *Service) Send(id, text string) error {
	return s.SendWithImages(id, text, nil)
}

// SendWithImages is Send with pictures the message carries. A message may be pictures alone. The message grants no
// launch: it may come from an extension, so only SendTyped hands the turn's launch grant its input.
func (s *Service) SendWithImages(id, text string, images []Image) error {
	return s.send(id, text, images, false)
}

// SendTyped adds text the user typed into the composer for this turn, with no pictures and nothing pasted, and lets the
// turn's launch grant read it. It is the only way a message reaches the grant: a message an extension sends, Ask Again
// and a retry in a new chat all start their turn without one.
func (s *Service) SendTyped(id, text string) error {
	return s.send(id, text, nil, true)
}

func (s *Service) send(id, text string, images []Image, typed bool) error {
	text = strings.TrimSpace(text)
	switch {
	case text == "" && len(images) == 0:
		return ErrEmpty
	case s.Busy(id):
		return ErrBusy
	}
	err := s.mutate(id, func(c *Chat) {
		message := s.message(AuthorUser, text, StatusComplete)
		message.Images = images
		c.Messages = append(c.Messages, message)
		if c.Title == "" {
			c.Title = TitleFor(titleText(text))
		}
	})
	if err != nil {
		return err
	}
	if typed && len(images) == 0 {
		return s.startTurn(id, typedMessage(text))
	}
	return s.startTurn(id, "")
}

// typedMessage is the message the user typed into the composer for the turn about to start: the one input a launch
// grant reads. It is empty for a turn that replays, forks or was seeded with a message.
type typedMessage string
