package aichat

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/design"
)

// renderMessage draws one transcript entry: the user's line as a bubble, a notice as a card, and a reply as Markdown.
// The row is made again only when its entry changes; a reply streaming in keeps its row and follows its text.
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

// reply draws an assistant entry: its reasoning as a block that opens on request, then its text. A reply with no text
// yet shows the progress of the turn, and a reply that stopped says so. A reply still arriving reads its text and
// reasoning live, so its row stays while they stream in.
func reply(p *page, row transcriptRow) {
	k := design.Tokens()
	m := row.message
	if m.Reasoning != "" || row.hasReasoning {
		reasoningBlock(p, row.index, p.reasoningText(row))
	}
	if strings.TrimSpace(m.Text) == "" && !row.hasText {
		if m.Status == chat.StatusStopped {
			ui.Text("Stopped").Style(s.FontSize(11), s.TextColor(k.Tertiary))
		}
		return
	}
	p.deps.Reply(p.replyText(row), row.arriving)
	if m.Status == chat.StatusStopped {
		ui.Text("Stopped").Style(s.FontSize(11), s.TextColor(k.Tertiary))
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
