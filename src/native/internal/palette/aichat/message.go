package aichat

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/design"
)

// renderMessage draws one transcript entry: the user's line as a bubble, a notice as a card, and a reply as Markdown.
// index is the entry's place in the transcript and last says whether it is the newest, which is the one a reply may
// still be arriving in.
func renderMessage(p *page, index int, m chat.Message, last bool) {
	switch m.Author {
	case chat.AuthorUser:
		if len(m.Images) > 0 {
			messagePictures(m.Images)
		}
		if len(m.Files) > 0 {
			messageFiles(m.Files)
		}
		if m.Text != "" {
			design.UserBubble(m.Text)
		}
	case chat.AuthorNotice:
		noticeCard(*m.Notice)
	case chat.AuthorTool:
		return
	default:
		reply(p, index, m, last)
	}
}

// reply draws an assistant entry: its reasoning as a block that opens on request, then its text. A reply with no text
// yet shows the progress of the turn, and a reply that stopped says so.
func reply(p *page, index int, m chat.Message, last bool) {
	k := design.Tokens()
	streaming := m.Status == chat.StatusStreaming
	if m.Reasoning != "" {
		reasoningBlock(p, index, m.Reasoning)
	}
	if strings.TrimSpace(m.Text) == "" {
		if m.Status == chat.StatusStopped {
			// TODO(mygo 1.0): .TextColor(k.Tertiary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text("Stopped").Style(s.FontSize(11), s.TextColor(k.Tertiary))
		}
		return
	}
	p.deps.Reply(m.Text, streaming && last)
	if m.Status == chat.StatusStopped {
		// TODO(mygo 1.0): .TextColor(k.Tertiary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("Stopped").Style(s.FontSize(11), s.TextColor(k.Tertiary))
	}
}

// noticeCard draws a notice: its title, then the words that say what to do next.
func noticeCard(notice chat.Notice) {
	k := design.Tokens()
	// TODO(mygo 1.0): .Background(k.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(k.EdgeSubtle) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(s.Gap(2), s.Padding(8, 12), s.Radius(8), s.Background(k.Surface), s.BorderWidth(1), s.BorderColor(k.EdgeSubtle)).Children(func() {
		// TODO(mygo 1.0): .TextColor(k.Strong) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(notice.Title).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(k.Strong))
		// TODO(mygo 1.0): .TextColor(k.Muted) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(notice.Message).Style(s.FontSize(12), s.TextColor(k.Muted))
	})
}
