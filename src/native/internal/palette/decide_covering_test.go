package palette

import "testing"

// TestDecideCoveringListsEveryCoveredThingAfterTheAnswers: Confirm stays first and Cancel second, then one row for each
// thing the answer covers, none of which answers.
func TestDecideCoveringListsEveryCoveredThingAfterTheAnswers(t *testing.T) {
	covers := []string{"Process 101: /Applications/Notes.app/Contents/MacOS/Notes", "Process 102: /Applications/Notes.app/Contents/MacOS/Helper"}
	view := DecideCovering("Force quit Notes", "Unsaved changes may be lost.", covers, func(bool) {})
	items := view.Search("")
	if len(items) != 4 || items[0].Title != "Force quit Notes" || items[1].Title != "Cancel" {
		t.Fatalf("items = %+v; want the action, Cancel, then the two processes", items)
	}
	for i, cover := range covers {
		if row := items[2+i]; row.Title != cover || len(row.Actions) != 0 {
			t.Fatalf("row %d = %+v; want %q with no action", i, row, cover)
		}
	}
}
