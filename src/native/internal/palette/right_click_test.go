package palette

import "testing"

// TestRightClickOnARowChoosesItAndOpensItsActionMenu checks a right-click opens the clicked row's menu without running
// it, as Command-K does on the chosen row.
func TestRightClickOnARowChoosesItAndOpensItsActionMenu(t *testing.T) {
	var ran []string
	h := newHarness(t, rowsView("Root", &ran, "Alpha", "Beta"), true)
	if err := h.tt.RightClick("Beta"); err != nil {
		t.Fatalf("right-click Beta: %v", err)
	}
	h.frame()
	if !h.p.actionsOpen || h.chosenTitle() != "Beta" || len(ran) != 0 {
		t.Fatalf("after a right-click: open %v, chosen %q, ran %v", h.p.actionsOpen, h.chosenTitle(), ran)
	}
}

// TestRightClickOnACardFocusesItAndOpensItsActionMenu checks a right-click on a widget card opens that card's menu
// without running its primary action.
func TestRightClickOnACardFocusesItAndOpensItsActionMenu(t *testing.T) {
	var ran []string
	h := newHarness(t, stripRoot(&ran), true)
	if err := h.tt.RightClick("Today"); err != nil {
		t.Fatalf("right-click the list card: %v", err)
	}
	h.frame()
	if !h.p.actionsOpen || h.focusedCardKey() != "c" || len(ran) != 0 {
		t.Fatalf("after a right-click: open %v, card %q, ran %v", h.p.actionsOpen, h.focusedCardKey(), ran)
	}
}
