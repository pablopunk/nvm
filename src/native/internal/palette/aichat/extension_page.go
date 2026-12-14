package aichat

import (
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
)

// page is the transcript state the renderer keeps while the chat lives: the list that scrolls the transcript.
type page struct {
	deps renderDeps
	live func(index int) chat.Message
	list *ui.ListElement[transcriptRow, int]
}

// renderDeps is what the transcript draws from: the Markdown of a reply, which follows src until done, and the clock
// of its progress rows.
type renderDeps struct {
	Reply func(src func() string, done func() bool)
	Now   func() time.Time
}

// newPage returns the transcript state that draws with deps and reads the entries live from live.
func newPage(deps renderDeps, live func(index int) chat.Message) *page {
	return &page{deps: deps, live: live}
}

// replyText is the text of the reply at entry index, read live as it streams in.
func (p *page) replyText(index int) func() string {
	return func() string { return p.live(index).Text }
}

// replyDone reports whether the reply at entry index stopped streaming, read live.
func (p *page) replyDone(index int) func() bool {
	return func() bool { return p.live(index).Status != chat.StatusStreaming }
}

// scrollToEnd shows the newest entry and has the list follow the transcript's end again.
func (p *page) scrollToEnd() {
	if p.list != nil {
		p.list.ScrollToEnd()
	}
}
