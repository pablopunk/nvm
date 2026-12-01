//go:build rig

package rigtest

import (
	"strings"
	"testing"
)

const (
	aiCopyRefused = "COPY-REFUSED-MARK"
	aiCopyAllowed = "COPY-ALLOWED-MARK"
	// aiCopyQuery finds the canary item. The canary adds a unique suffix the program never names, so only a question
	// that leaked the item's text could bring the whole canary to the model.
	aiCopyQuery    = "rig canary"
	aiCopyQuestion = "Copy this text to the clipboard"
)

// copyFoundClipboardItem finds the newest history item that holds query and puts it back on the clipboard. It returns
// nothing, so the item's text can reach the model only through what the host writes.
func copyFoundClipboardItem(query string) string {
	return `found, err := ctx.Tools().Call("nevermind.clipboard", "search-clipboard", map[string]any{"query": "` + query + `"})
if err != nil {
	return nil, err
}
item := found.([]any)[0].(map[string]any)
_, err = ctx.Tools().Call("nevermind.clipboard", "copy-clipboard-item", map[string]any{"id": item["id"]})
return nil, err`
}

// TestJourneyAIProgramClipboardCopyKeepsTheItemFromTheModel: a program copies a clipboard history item back. The
// question shows the item's whole text to the user. Ctrl+D refuses the copy and Ctrl+Enter allows it in the next turn;
// neither answer sends the item's text to the model, which reads only the tool's name and the outcome.
func TestJourneyAIProgramClipboardCopyKeepsTheItemFromTheModel(t *testing.T) {
	canary := uniqueClipboardText(aiCopyQuery)
	searchQuestion := "Read the clipboard history items that contain “" + aiCopyQuery + "”"
	app, fake := launchSignedInWithScript(t, "", scriptOf(
		programTurn(t, "call_copy_refused", copyFoundClipboardItem(aiCopyQuery), aiCopyRefused),
		programTurn(t, "call_copy_allowed", copyFoundClipboardItem(aiCopyQuery), aiCopyAllowed),
	))
	must(t, app.ClipboardSet(canary))
	openRootCommand(t, app, "Clipboard History", "Search Clipboard History")
	waitForRow(t, app, canary, clipWait)
	hidePalette(t, app)

	askFirstQuestion(t, app, "Copy my rig canary again")
	waitForApproval(t, app, searchQuestion)
	allowApproval(t, app)
	waitForApproval(t, app, aiCopyQuestion)
	shoot(t, app, "ai-clipboard-copy-1-asks-with-allow")
	refuseApproval(t, app)
	waitForTurnEnd(t, app, aiCopyRefused)
	modelReceived(t, fake, "“copy-clipboard-item” of", "the user declined")
	modelNeverReceived(t, fake, canary)

	askFollowUp(t, app, "Try again, I will allow it")
	waitForApproval(t, app, searchQuestion)
	allowApproval(t, app)
	waitForApproval(t, app, aiCopyQuestion)
	allowApproval(t, app)
	waitForTurnEnd(t, app, aiCopyAllowed)
	modelReceived(t, fake, "used “copy-clipboard-item” of")
	modelNeverReceived(t, fake, canary)
	shoot(t, app, "ai-clipboard-copy-2-allowed")
}

// modelNeverReceived fails when any chat request the model received holds text.
func modelNeverReceived(t *testing.T, fake *FakeBackend, text string) {
	t.Helper()
	for i, body := range chatRequestBodies(fake) {
		if strings.Contains(body, text) {
			t.Fatalf("chat request %d sent %q to the model", i, text)
		}
	}
}
