//go:build rig

package rigtest

import (
	"strings"
	"testing"
)

const (
	aiCopyRefused = "COPY-REFUSED-MARK"
	aiCopyLater   = "COPY-LATER-MARK"
	aiCopyDone    = "COPY-DONE-MARK"
	// aiCopyQuery finds the canary item. The canary adds a unique suffix the program never names, so only the allowed
	// read can bring the whole canary to the model.
	aiCopyQuery = "rig canary"
	// aiCopyBackQuery finds the second of the two copies of the copy-back journey.
	aiCopyBackQuery = "rig beta"
	// aiCopyQuestion opens the question of a copy, which the host writes from the history item.
	aiCopyQuestion = "Copy back to the clipboard: text, copied"
	// aiPrivateTurnRefusal is what the model reads of an extension tool after the turn read private data.
	aiPrivateTurnRefusal = "extension tools are unavailable after reading private data in this turn"
)

// searchThenCallAnExtensionTool reads the clipboard history and then calls an extension's tool.
func searchThenCallAnExtensionTool(query string) string {
	return `if _, err := ctx.Clipboard().List(api.ClipboardQuery{Text: "` + query + `"}); err != nil {
	return nil, err
}
return ctx.Tools().Call("nevermind.snippets", "search-snippets", map[string]any{"query": "sig"})`
}

// copyFoundClipboardItem finds the newest history item that holds query and puts it back on the clipboard.
func copyFoundClipboardItem(query string) string {
	return `items, err := ctx.Clipboard().List(api.ClipboardQuery{Text: "` + query + `"})
if err != nil || len(items) == 0 {
	return "nothing found", err
}
_, err = ctx.Clipboard().Copy(items[0].ID)
return nil, err`
}

// TestJourneyAIFindsAClipboardItemAndCopiesItBack: the user copies two things, then asks the AI to find one and copy it
// back. The search asks once; the copy is host code, so the private turn runs it, and it asks once with a preview of
// the exact item and the disclosure label. After both allows the clipboard holds that item.
func TestJourneyAIFindsAClipboardItemAndCopiesItBack(t *testing.T) {
	alpha, beta := uniqueClipboardText("rig alpha"), uniqueClipboardText(aiCopyBackQuery)
	app, fake := launchSignedInWithScript(t, "", scriptOf(
		programTurn(t, "call_copy_back", copyFoundClipboardItem(aiCopyBackQuery), aiCopyDone),
	))
	copyIntoHistory(t, app, beta)
	copyIntoHistory(t, app, alpha)

	askFirstQuestion(t, app, "Find my rig beta copy and put it back on the clipboard")
	waitForApproval(t, app, clipboardSearchQuestion(aiCopyBackQuery))
	shoot(t, app, "ai-clipboard-copy-back-1-search-asks")
	allowApproval(t, app)
	waitForApproval(t, app, aiCopyQuestion)
	shoot(t, app, "ai-clipboard-copy-back-2-copy-asks-with-the-item")
	allowApproval(t, app)
	waitForTurnEnd(t, app, aiCopyDone)
	if current, err := app.ClipboardGet(); err != nil || current != beta {
		t.Fatalf("the clipboard holds %q (%v); want the found item %q", current, err, beta)
	}
	modelNeverReceived(t, fake, aiPrivateTurnRefusal)
	shoot(t, app, "ai-clipboard-copy-back-3-copied")
}

// copyIntoHistory copies text and waits until the clipboard history shows it, so the next copy does not replace it unseen.
func copyIntoHistory(t *testing.T, app *App, text string) {
	t.Helper()
	must(t, app.ClipboardSet(text))
	openRootCommand(t, app, "Clipboard History", "Search Clipboard History")
	waitForRow(t, app, text, clipWait)
	hidePalette(t, app)
}

// TestJourneyAIProgramClipboardReadStopsExtensionTools: a program reads the clipboard history, which the user allows,
// and then calls an extension tool. That turn has read private data, so the tool is refused without a question; the
// model reads why. The next turn's request holds the transcript's stub, not the item's text.
func TestJourneyAIProgramClipboardReadStopsExtensionTools(t *testing.T) {
	canary := uniqueClipboardText(aiCopyQuery)
	app, fake := launchSignedInWithScript(t, "", scriptOf(
		programTurn(t, "call_tool_after_read", searchThenCallAnExtensionTool(aiCopyQuery), aiCopyRefused),
		answerTurn(aiCopyLater),
	))
	must(t, app.ClipboardSet(canary))
	openRootCommand(t, app, "Clipboard History", "Search Clipboard History")
	waitForRow(t, app, canary, clipWait)
	hidePalette(t, app)

	askFirstQuestion(t, app, "Find my rig canary and my signature snippet")
	waitForApproval(t, app, clipboardSearchQuestion(aiCopyQuery))
	allowApproval(t, app)
	waitForTurnEnd(t, app, aiCopyRefused)
	modelReceived(t, fake, aiPrivateTurnRefusal)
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
