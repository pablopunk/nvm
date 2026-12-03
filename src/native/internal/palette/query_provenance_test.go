package palette

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/search"
)

// TestAKeyQueuedAfterArrowDownEditsTheRestoredDraft: ArrowDown past the newest query restores the draft as the key
// arrives, and a key queued behind it, before any frame, edits that draft and keeps it the human's.
func TestAKeyQueuedAfterArrowDownEditsTheRestoredDraft(t *testing.T) {
	var ran []string
	history := NewQueryHistory([]string{"earlier question"}, nil)
	h := newHarness(t, rowsView("Root", &ran, "Alpha"), true, func(o *Options) { o.History = history })
	h.typeText("quit Slack")
	h.key(0, ui.KeyUp)
	if h.p.Query() != "earlier question" {
		t.Fatalf("ArrowUp recalled %q; want the earlier question", h.p.Query())
	}
	h.tt.Key(0, ui.KeyDown)
	h.tt.Type("!")
	h.frame()
	if h.p.Query() != "quit Slack!" || !h.p.queryTypedByHuman() {
		t.Fatalf("the field holds %q typed=%v; want the restored draft with the queued key, as the human's", h.p.Query(), h.p.queryTypedByHuman())
	}
}

// TestRetypingAPrefillIsTheHumansText: deleting a prefill and typing the same words again makes them the human's, as
// any edit does, whatever the text ends up being.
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
