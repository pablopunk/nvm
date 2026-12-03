package palette

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/search"
)

// TestAKeyQueuedAfterArrowDownEditsTheRestoredDraft: ArrowUp recalls, ArrowDown restores the draft, and a key queued
// behind them, all before any frame, edits that draft at its end and keeps it the human's.
func TestAKeyQueuedAfterArrowDownEditsTheRestoredDraft(t *testing.T) {
	var ran []string
	history := NewQueryHistory([]string{"earlier question"}, nil)
	h := newHarness(t, rowsView("Root", &ran, "Alpha"), true, func(o *Options) { o.History = history })
	h.typeText("quit Slack")
	h.tt.Key(0, ui.KeyUp)
	h.tt.Key(0, ui.KeyDown)
	h.tt.Type("!")
	h.frame()
	if h.p.Query() != "quit Slack!" || !h.p.queryTypedByHuman() {
		t.Fatalf("the field holds %q typed=%v; want the restored draft with the queued key, as the human's", h.p.Query(), h.p.queryTypedByHuman())
	}
}

// TestRetypingAPrefillIsTheHumansText: clearing a prefill makes the field clean, so the same words typed again are the
// human's.
func TestRetypingAPrefillIsTheHumansText(t *testing.T) {
	var ran []string
	var typed []bool
	ai := &View{Title: "AI Chat", Search: func(string) []search.Item { return nil }}
	h := newHarness(t, rowsView("Root", &ran, "Alpha"), true, func(o *Options) {
		o.AskAI = func(_ string, wasTyped bool) *View {
			typed = append(typed, wasTyped)
			return ai
		}
	})
	h.p.SetQuery("quit Slack")
	h.frame()
	h.key(Mod, ui.KeyA)
	h.key(0, ui.KeyBackspace)
	h.typeText("quit Slack")
	h.key(0, ui.KeyTab)
	if h.p.Top() != ai || len(typed) != 1 || !typed[0] {
		t.Fatalf("Ask AI typed = %v (query %q); want the retyped words as the human's", typed, h.p.Query())
	}
}

// TestArrowLeftAfterAnUnframedKeyStaysInTheField: in an empty page, a character typed and ArrowLeft pressed before any
// frame move the caret; the span the last frame drew is stale, so the arrow never leaves the page.
func TestArrowLeftAfterAnUnframedKeyStaysInTheField(t *testing.T) {
	var ran []string
	h := newHarness(t, rowsView("Root", &ran, "Alpha"), true)
	h.p.Push(rowsView("Sub", &ran, "Gamma"))
	h.frame()
	h.tt.Type("a")
	h.tt.Key(0, ui.KeyLeft)
	h.frame()
	if h.p.Top().Title != "Sub" || h.p.Query() != "a" {
		t.Fatalf("top %q, query %q; want the page kept and the typed text in the field", h.p.Top().Title, h.p.Query())
	}
}
