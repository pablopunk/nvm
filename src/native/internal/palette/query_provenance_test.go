package palette

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/search"
)

// TestAKeyQueuedAfterArrowDownEditsTheRestoredDraft: ArrowUp recalls, ArrowDown restores the draft, and a key behind
// them edits that draft at its end and keeps it the human's, all delivered before any render.
func TestAKeyQueuedAfterArrowDownEditsTheRestoredDraft(t *testing.T) {
	var ran []string
	history := NewQueryHistory([]string{"earlier question"}, nil)
	h := newHarness(t, rowsView("Root", &ran, "Alpha"), true, func(o *Options) { o.History = history })
	h.typeText("quit Slack")
	h.tt.Batch(func() {
		h.tt.Key(0, ui.KeyUp)
		if h.p.Query() != "earlier question" {
			t.Errorf("ArrowUp recalled %q as it arrived; want the earlier question", h.p.Query())
		}
		h.tt.Key(0, ui.KeyDown)
		h.tt.Type("!")
	})
	if h.p.Query() != "quit Slack!" || !h.p.queryTypedByHuman() {
		t.Fatalf("the field holds %q typed=%v; want the restored draft with the queued key, as the human's", h.p.Query(), h.p.queryTypedByHuman())
	}
}

// TestUndoAfterClearingAPrefillNeverBringsItBackAsTyped: clearing a prefill cleans the field and discards its undo
// history, so an undo cannot restore the host's text as the human's.
func TestUndoAfterClearingAPrefillNeverBringsItBackAsTyped(t *testing.T) {
	var ran []string
	h := newHarness(t, rowsView("Root", &ran, "Alpha"), true)
	h.p.SetQuery("force quit every app")
	h.frame()
	h.key(Mod, ui.KeyA)
	h.key(0, ui.KeyBackspace)
	h.frame()
	h.key(Mod, ui.KeyZ)
	if h.p.Query() != "" && h.p.queryTypedByHuman() {
		t.Fatalf("undo brought back %q as typed by the human", h.p.Query())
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

// TestArrowLeftAfterAHostRewriteStaysInTheField: the host rewrites the field with the same text and a caret elsewhere,
// and ArrowLeft arrives before a frame. The last frame's span is stale even though the text matches, so the arrow moves
// the caret, as the letter typed after it shows, instead of leaving the page or being swallowed.
func TestArrowLeftAfterAHostRewriteStaysInTheField(t *testing.T) {
	var ran []string
	h := newHarness(t, rowsView("Root", &ran, "Alpha"), true)
	h.p.Push(rowsView("Sub", &ran, "Gamma"))
	h.frame()
	h.p.query.buffer.SetSelecting("abc", 0, 0)
	h.frame()
	h.tt.Batch(func() {
		h.p.query.buffer.SetSelecting("abc", 3, 3)
		h.tt.Key(0, ui.KeyLeft)
		h.tt.Type("Z")
	})
	if h.p.Top().Title != "Sub" || h.p.Query() != "abZc" {
		t.Fatalf("top %q, query %q; want the page kept and the arrow to move the caret before Z", h.p.Top().Title, h.p.Query())
	}
}
