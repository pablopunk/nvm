package aichat

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
)

// page is the transcript state the renderer keeps while the chat lives: the list that scrolls the transcript, and which
// reasoning blocks the user opened, by the index of their transcript entry.
type page struct {
	deps         renderDeps
	live         func(index int) chat.Message
	list         *ui.ListElement[transcriptRow, int]
	thinkingOpen map[int]*ui.Signal[bool]
}

// renderDeps is what the transcript draws from: the Markdown of a reply, which follows src, and the clock of its progress
// rows.
type renderDeps struct {
	Reply func(src func() string, streaming bool)
	Now   func() time.Time
}

// newPage returns the transcript state that draws with deps and reads the entries still arriving from live.
func newPage(deps renderDeps, live func(index int) chat.Message) *page {
	return &page{deps: deps, live: live, thinkingOpen: map[int]*ui.Signal[bool]{}}
}

// replyText is the text the reply of row shows: the row's own, or, while it arrives, the text as it streams in.
func (p *page) replyText(row transcriptRow) func() string {
	if !row.arriving {
		text := row.message.Text
		return func() string { return text }
	}
	return func() string { return p.live(row.index).Text }
}

// reasoningText is the reasoning the reply of row shows, as replyText is its text.
func (p *page) reasoningText(row transcriptRow) func() string {
	if !row.arriving {
		reasoning := row.message.Reasoning
		return func() string { return reasoning }
	}
	return func() string { return p.live(row.index).Reasoning }
}

// scrollToEnd shows the newest entry and has the list follow the transcript's end again.
func (p *page) scrollToEnd() {
	if p.list != nil {
		p.list.ScrollToEnd()
	}
}

// thinkingSignal is whether the reasoning block of entry index is open, kept while the chat lives so a streamed reply,
// whose row is made again with each part, keeps it open.
func (p *page) thinkingSignal(index int) *ui.Signal[bool] {
	open, ok := p.thinkingOpen[index]
	if !ok {
		open = ui.NewSignal(false)
		p.thinkingOpen[index] = open
	}
	return open
}

// isThinkingOpen reports whether the user opened the reasoning block of entry index.
func (p *page) isThinkingOpen(index int) bool {
	open, ok := p.thinkingOpen[index]
	return ok && open.Peek()
}
