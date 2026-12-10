package palette

import (
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/search"
)

// reorderHarness is a palette on a reorderable page of three rows, and the orders the page received.
func reorderHarness(t *testing.T) (*Palette, *View, *[][]string) {
	t.Helper()
	var got [][]string
	view := &View{Title: "Rows"}
	view.Reorder = func(order []string, _ string) { got = append(got, order) }
	h := newHarness(t, view, true)
	rows := []search.Item{{ID: "a", Title: "A"}, {ID: "b", Title: "B"}, {ID: "c", Title: "C"}}
	h.p.showRows(view, "", rows, true, false)
	return h.p, view, &got
}

func TestADropHandsThePageItsRowsInTheNewOrder(t *testing.T) {
	p, view, got := reorderHarness(t)
	p.reorderRows(view, p.resultKeys(), []int{2}, 0)
	if len(*got) != 1 || !slices.Equal((*got)[0], []string{"c", "a", "b"}) {
		t.Fatalf("orders %v", *got)
	}
}

func TestADropOnRowsThatChangedOrWhileFilteringIsRefused(t *testing.T) {
	p, view, got := reorderHarness(t)
	stale := append([]string(nil), p.resultKeys()...)
	p.showRows(view, "", []search.Item{{ID: "a", Title: "A"}, {ID: "c", Title: "C"}}, true, false)
	p.reorderRows(view, stale, []int{2}, 0)
	p.query.setByHost("a")
	p.reorderRows(view, p.resultKeys(), []int{1}, 0)
	if len(*got) != 0 {
		t.Fatalf("orders %v, want none", *got)
	}
}
