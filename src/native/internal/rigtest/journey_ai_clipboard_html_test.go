//go:build rig

package rigtest

import (
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	aiHTMLCopyDone = "HTML-COPY-DONE-MARK"
	// aiHTMLQuery finds the formatted copy the desktop fixture makes.
	aiHTMLQuery = "rig html bold"
	// aiHTMLCopyQuestion opens the question of a formatted item's copy, which goes back as plain text only.
	aiHTMLCopyQuestion = "Copy back to the clipboard as plain text"
)

// TestJourneyAICopiesAnHTMLItemBackAsPlainText: the user copies formatted text, then asks the AI to put it back. The copy
// question says it copies as plain text, and after the allow the clipboard holds the text alone, without HTML.
func TestJourneyAICopiesAnHTMLItemBackAsPlainText(t *testing.T) {
	home := t.TempDir()
	seedExtensionFolder(t, home, "acme.desktop")
	app, _ := launchSignedInWithScript(t, home, scriptOf(
		programTurn(t, "call_copy_html", copyFoundClipboardItem(aiHTMLQuery), aiHTMLCopyDone),
	))
	openExtensionsView(t, app)
	enableThroughReview(t, app, "desktop", "Desktop fixture")
	hidePalette(t, app)
	copied := copyHTMLIntoHistory(t, app)

	askFirstQuestion(t, app, "Put my rig html bold copy back on the clipboard")
	waitForApproval(t, app, clipboardSearchQuestion(aiHTMLQuery))
	allowApproval(t, app)
	waitForApproval(t, app, aiHTMLCopyQuestion)
	shoot(t, app, "ai-clipboard-html-1-copy-asks-as-plain-text")
	allowApproval(t, app)
	waitForTurnEnd(t, app, aiHTMLCopyDone)
	if text, err := app.ClipboardGet(); err != nil || text != copied {
		t.Fatalf("the clipboard holds %q (%v); want the plain text %q", text, err, copied)
	}
	if targets, err := app.ClipboardTargets(); err != nil || slices.Contains(targets, "text/html") {
		t.Fatalf("the clipboard offers %v (%v); want no HTML", targets, err)
	}
	shoot(t, app, "ai-clipboard-html-2-copied-as-plain-text")
}

// copyHTMLIntoHistory runs the desktop fixture's formatted copy, checks the clipboard offers HTML, and waits until the
// clipboard history shows the copy. It returns the copy's plain text.
func copyHTMLIntoHistory(t *testing.T, app *App) string {
	t.Helper()
	must(t, app.SummonPalette())
	clearSearch(t, app)
	must(t, app.Type("fixture html"))
	waitForRow(t, app, "Fixture copy HTML", elementWait)
	must(t, app.Key("Return"))
	copied := waitForClipboardPrefix(t, app, aiHTMLQuery)
	if targets, err := app.ClipboardTargets(); err != nil || !slices.Contains(targets, "text/html") {
		t.Fatalf("the fixture's copy offers %v (%v); want HTML", targets, err)
	}
	hidePalette(t, app)
	openRootCommand(t, app, "Clipboard History", "Search Clipboard History")
	waitForRow(t, app, copied, clipWait)
	hidePalette(t, app)
	return copied
}

// waitForClipboardPrefix waits until the clipboard's text starts with prefix, and returns it.
func waitForClipboardPrefix(t *testing.T, app *App, prefix string) string {
	t.Helper()
	deadline := time.Now().Add(elementWait)
	for {
		if text, err := app.ClipboardGet(); err == nil && strings.HasPrefix(text, prefix) {
			return text
		}
		if time.Now().After(deadline) {
			t.Fatalf("the clipboard never held text starting with %q", prefix)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
