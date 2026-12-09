package palette

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/search"
)

// TestATypicalSessionReadsNoSignalOnce checks the palette's view follows what it reads: typing, an arrow, Enter into a
// page and Escape back read no signal outside a binding, write none where the view is made, and leave no effect that
// never runs again.
func TestATypicalSessionReadsNoSignalOnce(t *testing.T) {
	var ran []string
	sub := rowsView("Sub", &ran, "Gamma", "Delta")
	root := &View{Title: "Root", Search: func(string) []search.Item {
		return []search.Item{
			{Kind: "Test", Title: "Alpha", Actions: []search.Action{{Title: "Open", Run: func(h search.Host) { h.Push(sub) }}}},
			{Kind: "Test", Title: "Beta", Actions: []search.Action{{Title: "Open", Run: func(h search.Host) { h.Push(sub) }}}},
		}
	}}
	h := newHarness(t, root, true)
	h.typeText("a")
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyUp)
	h.key(0, ui.KeyEnter)
	if h.p.Top() != sub {
		t.Fatal("Enter did not open the page")
	}
	h.typeText("g")
	h.key(0, ui.KeyDown)
	h.key(0, ui.KeyEscape)
	if h.p.Top() != root {
		t.Fatal("Escape did not go back to the root")
	}
	if u := h.tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside a binding: %v", u)
	}
	if w := h.tt.OwnedWrites(); len(w) > 0 {
		t.Errorf("signals written while the view was made: %v", w)
	}
	if e := h.tt.StaticEffects(); len(e) > 0 {
		t.Errorf("effects that read no signal: %v", e)
	}
}
