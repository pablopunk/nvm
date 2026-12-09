package palette

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/search"
)

// TestAModifierUnderAStillPointerKeepsTheKeyboardChoice is the form journey's Ctrl+Enter: the pointer rests over one
// row while the keys choose another, and Ctrl going down must not move the choice to the row under the pointer.
func TestAModifierUnderAStillPointerKeepsTheKeyboardChoice(t *testing.T) {
	var ran []string
	h := newHarness(t, twoActionView("List", &ran, "Alpha", "Beta", "Gamma", "Delta"), true)
	movePointerOver(h, "Gamma")
	movePointerOver(h, "Delta")
	h.key(0, ui.KeyUp)
	h.key(0, ui.KeyUp)
	if got := h.chosenTitle(); got != "Beta" {
		t.Fatalf("the keys chose %q; want Beta", got)
	}

	h.tt.HoldModifiers(ui.Ctrl)
	h.tt.HoldModifiers(0)
	h.frame()

	if got := h.chosenTitle(); got != "Beta" {
		t.Fatalf("Ctrl under the still pointer chose %q; want the keyboard's Beta", got)
	}
}

// TestRowsKeepTheirElementWhileTheirTitleChanges is the typing journey: a row whose title follows the query keeps the
// list row assistive technology and the rig read, as it did before the port, instead of a new one for each key.
func TestRowsKeepTheirElementWhileTheirTitleChanges(t *testing.T) {
	root := &View{Title: "Root", Search: func(q string) []search.Item {
		return []search.Item{{ID: "automate", Kind: "Test", Title: "Automate " + q, Actions: []search.Action{{Title: "Run", Run: func(search.Host) {}}}}}
	}}
	h := newHarness(t, root, true)
	h.typeText("he")
	before := listItemIDs(h, "Automate he")
	h.typeText("llo")
	after := listItemIDs(h, "Automate hello")
	if len(before) != 1 || len(after) != 1 || before[0] != after[0] {
		t.Fatalf("the row was made anew as its title changed: list items %v, then %v", before, after)
	}
}

// listItemIDs are the IDs of the list rows assistive technology reads with label.
func listItemIDs(h *harness, label string) []uint64 {
	var ids []uint64
	for _, node := range h.tt.Access().Nodes {
		if node.Role == ui.RoleListItem && node.Label == label {
			ids = append(ids, node.ID)
		}
	}
	return ids
}

// TestASubViewShowsItsChosenRow checks the chosen row's plate follows the keys on a page pushed over the root, whose
// list is made after the root's was taken down.
func TestASubViewShowsItsChosenRow(t *testing.T) {
	var ran []string
	h := newHarness(t, twoActionView("Root", &ran, "One", "Two"), true)
	h.p.Push(twoActionView("Sub", &ran, "Alpha", "Beta", "Gamma"))
	h.frame()
	h.key(0, ui.KeyDown)
	if !h.p.isChosen(h.p.chosenListKey()) {
		t.Fatalf("the row the keys chose on a pushed page is not drawn chosen")
	}
}
