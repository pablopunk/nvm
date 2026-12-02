//go:build rig

package rigtest

import "testing"

// TestJourneyClipboardHistoryShowsACopyMadeWhileItIsOpen: the user opens Clipboard History and then copies something.
// The watcher records the copy after the page opened, and the open page shows it without being reopened.
func TestJourneyClipboardHistoryShowsACopyMadeWhileItIsOpen(t *testing.T) {
	app := Launch(t, Options{})
	openRootCommand(t, app, "Clipboard History", "Search Clipboard History")
	copied := uniqueClipboardText("rig open copy")
	must(t, app.ClipboardSet(copied))
	waitForRow(t, app, copied, clipWait)
	shoot(t, app, "clipboard-follow-1-copy-shows-on-the-open-page")
}
