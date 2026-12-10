package palette

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A host that replaces the query (a form leaving a field edit) and an arrow arriving right after it: the arrow moves the
// choice at once, in order with the Enter that follows it.
func TestArrowArrivingBeforeTheFieldCatchesUpWithAReplacedQueryStepsAtOnce(t *testing.T) {
	var ran []string
	h := newHarness(t, rowsView("Rows", &ran, "One", "Two", "Three", "Four"), true)
	h.typeText("Ada Lovelace")
	h.p.SetQuery("")
	for want := 1; want <= 3; want++ {
		if handled := h.p.arrowOnArrival(ui.KeyDown); !handled || h.p.chosen != want {
			t.Fatalf("Down %d: handled %v, chosen %d", want, handled, h.p.chosen)
		}
	}
}

func TestArrowOnArrivalTakesTheArrowWhenTheFieldHoldsTheQuery(t *testing.T) {
	var ran []string
	h := newHarness(t, rowsView("Rows", &ran, "One", "Two"), true)
	if handled := h.p.arrowOnArrival(ui.KeyDown); !handled {
		t.Fatal("the arrow was not taken")
	}
}

// The focused search field takes ArrowDown as the key arrives, in order with the Enter pressed behind it.
func TestFocusedSearchFieldTakesTheArrowsWithoutAFrameShortcut(t *testing.T) {
	var ran []string
	h := newHarness(t, rowsView("Rows", &ran, "One", "Two", "Three", "Four"), true)
	h.frame()
	if !h.tt.Focused("Search") {
		t.Fatal("the search field should have the keyboard")
	}
	for want := 1; want <= 3; want++ {
		h.key(0, ui.KeyDown)
		if h.p.chosen != want {
			t.Fatalf("Down %d chose row %d", want, h.p.chosen)
		}
	}
	h.key(0, ui.KeyEnter)
	if len(ran) != 1 || ran[0] != "Four" {
		t.Fatalf("ran %v, want [Four]", ran)
	}
}
