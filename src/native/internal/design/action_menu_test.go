package design

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSearchableActionMenuFiltersAsTheQueryChangesAndRunsTheClickedRow types into the menu's field, checks the rows
// are made again from the query, and that a click and Enter reach the caller.
func TestSearchableActionMenuFiltersAsTheQueryChangesAndRunsTheClickedRow(t *testing.T) {
	query := ui.NewSignal("")
	titles := []string{"Copy to Clipboard", "Paste", "Pin"}
	clicked, submitted := -1, 0
	rows := func() []MenuRow {
		var out []MenuRow
		for _, title := range titles {
			if strings.Contains(strings.ToLower(title), strings.ToLower(query.Get())) {
				out = append(out, MenuRow{Title: title})
			}
		}
		return out
	}
	search := MenuSearch{Query: query, OnSubmit: func() { submitted++ }}
	on := MenuActions{OnClick: func(row int) { clicked = row }}
	tt := ui.NewTester(func() { SearchableActionMenu(search, rows, on) }, 480, 400)
	tt.Frame()
	if err := tt.Focus("Search actions"); err != nil {
		t.Fatal(err)
	}
	tt.Type("pa")
	tt.Frame()
	if tt.HasText("Pin") || !tt.HasText("Paste") {
		t.Fatalf("rows after typing %q: %v", query.Peek(), tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	if submitted != 1 {
		t.Fatalf("Enter ran OnSubmit %d times, want once", submitted)
	}
	if err := tt.Click("Paste"); err != nil {
		t.Fatal(err)
	}
	if clicked != 0 {
		t.Fatalf("clicked row = %d, want 0, the only row left", clicked)
	}
}
