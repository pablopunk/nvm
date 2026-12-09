package aichat

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// page is the transcript state the renderer keeps between frames: the scroll of the transcript, and which reasoning
// blocks the user opened, by the index of their transcript entry.
type page struct {
	deps         renderDeps
	list         ui.ListState
	thinkingOpen map[int]bool
}

// renderDeps is what the transcript draws from: the Markdown of a reply, and the clock of its progress rows.
type renderDeps struct {
	Reply func(src string, streaming bool)
	Now   func() time.Time
}

// newPage returns the transcript state that draws with deps.
func newPage(deps renderDeps) *page {
	// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
	return &page{deps: deps, list: ui.ListState{FollowEnd: true}, thinkingOpen: map[int]bool{}}
}
