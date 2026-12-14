package aichat

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/design"
)

// renderMessage draws one transcript entry: the user's line as a bubble, a notice as a card, and a reply as Markdown.
// The row is made again only when its row changes; a reply keeps its row and follows its text.
func renderMessage(p *page, row transcriptRow) {
	m := row.message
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
		reply(p, row)
	}
}

// reply draws an assistant entry: its text, read live so the row stays while it streams in and when it ends, and a line
// when it stopped. The model's reasoning and its tool steps show only in the live status above the composer while the
// turn runs, never in the conversation.
func reply(p *page, row transcriptRow) {
	if row.hasText {
		p.deps.Reply(p.replyText(row.index), p.replyDone(row.index))
	}
	if row.stopped {
		ui.Text("Stopped").Style(s.FontSize(11), s.TextColor(design.Tokens().Tertiary))
	}
}

// noticeCard draws a notice: its title, then the words that say what to do next.
func noticeCard(notice chat.Notice) {
	k := design.Tokens()
	ui.Column().Style(s.Gap(2), s.Padding(8, 12), s.Radius(8), s.Background(k.Surface), s.BorderWidth(1), s.BorderColor(k.EdgeSubtle)).Children(func() {
		ui.Text(notice.Title).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(k.Strong))
		ui.Text(notice.Message).Style(s.FontSize(12), s.TextColor(k.Muted))
	})
}
