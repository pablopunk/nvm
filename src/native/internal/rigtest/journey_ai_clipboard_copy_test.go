//go:build rig

package rigtest

import (
	"strings"
	"testing"
)

const (
	aiCopyRefused = "COPY-REFUSED-MARK"
	aiCopyLater   = "COPY-LATER-MARK"
	// aiCopyQuery finds the canary item. The canary adds a unique suffix the program never names, so only the allowed
	// read can bring the whole canary to the model.
	aiCopyQuery = "rig canary"
	// aiPrivateTurnRefusal is what the model reads of an extension tool after the turn read private data.
	aiPrivateTurnRefusal = "extension tools are unavailable after reading private data in this turn"
)

// copyFoundClipboardItem finds the newest history item that holds query and puts it back on the clipboard.
func copyFoundClipboardItem(query string) string {
	return `found, err := ctx.Tools().Call("nevermind.clipboard", "search-clipboard", map[string]any{"query": "` + query + `"})
if err != nil {
	return nil, err
}
item := found.([]any)[0].(map[string]any)
_, err = ctx.Tools().Call("nevermind.clipboard", "copy-clipboard-item", map[string]any{"id": item["id"]})
return nil, err`
}

// TestJourneyAIProgramClipboardReadStopsExtensionTools: a program reads the clipboard history, which the user allows,
// and then calls an extension tool to copy an item back. That turn has read private data, so the copy is refused
// without a question and the clipboard keeps what it had; the model reads why. The next turn's request holds the
// transcript's stub, not the item's text.
func TestJourneyAIProgramClipboardReadStopsExtensionTools(t *testing.T) {
	canary := uniqueClipboardText(aiCopyQuery)
	app, fake := launchSignedInWithScript(t, "", scriptOf(
		programTurn(t, "call_copy_after_read", copyFoundClipboardItem(aiCopyQuery), aiCopyRefused),
		answerTurn(aiCopyLater),
	))
	must(t, app.ClipboardSet(canary))
	openRootCommand(t, app, "Clipboard History", "Search Clipboard History")
	waitForRow(t, app, canary, clipWait)
	hidePalette(t, app)
	must(t, app.ClipboardSet("rig placeholder"))

	askFirstQuestion(t, app, "Copy my rig canary again")
	waitForApproval(t, app, clipboardSearchQuestion(aiCopyQuery))
	allowApproval(t, app)
	waitForTurnEnd(t, app, aiCopyRefused)
	modelReceived(t, fake, aiPrivateTurnRefusal)
	if current, err := app.ClipboardGet(); err != nil || current != "rig placeholder" {
		t.Fatalf("the refused copy changed the clipboard to %q (%v)", current, err)
	}
	shoot(t, app, "ai-clipboard-copy-1-refused-after-private-read")

	askFollowUp(t, app, "What did you find?")
	waitForTurnEnd(t, app, aiCopyLater)
	if later := lastProgramResult(t, fake); strings.Contains(later, canary) {
		t.Fatalf("the next turn replays the private read: %q", tailOf(later, 600))
	}
	modelNeverReceived(t, fake, aiCopyRefused)
	shoot(t, app, "ai-clipboard-copy-2-next-turn-keeps-a-stub")
}

// modelNeverReceived fails when any chat request the model received holds text, such as a private turn's own answer,
// which only a later turn's history could carry.
func modelNeverReceived(t *testing.T, fake *FakeBackend, text string) {
	t.Helper()
	modelNeverReceivedAfter(t, fake, 0, text)
}

// modelNeverReceivedAfter fails when a chat request from the first-th on holds text.
func modelNeverReceivedAfter(t *testing.T, fake *FakeBackend, first int, text string) {
	t.Helper()
	for i, body := range chatRequestBodies(fake) {
		if i >= first && strings.Contains(body, text) {
			t.Fatalf("chat request %d sent %q to the model", i, text)
		}
	}
}
