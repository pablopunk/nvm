//go:build rig

package rigtest

import (
	"strings"
	"testing"
)

const (
	aiClipboardRefused = "CLIPBOARD-REFUSED-MARK"
	aiClipboardRead    = "CLIPBOARD-READ-MARK"
	aiClipboardLater   = "CLIPBOARD-LATER-MARK"
	// aiClipboardQuery is what the program searches for. The copied text adds a unique suffix the program never names,
	// so only a read that ran can bring the whole text to the model.
	aiClipboardQuery = "rig sensitive"
)

// searchClipboard searches the clipboard history for query.
func searchClipboard(query string) string {
	return `return ctx.Tools().Call("nevermind.clipboard", "search-clipboard", map[string]any{"query": "` + query + `"})`
}

// clipboardSearchQuestion is the question the host writes for searchClipboard from the declaration and the arguments.
func clipboardSearchQuestion(query string) string {
	return `Clipboard History: Use “search-clipboard” with {"query":"` + query + `"}`
}

// TestJourneyAIProgramReadsClipboardHistoryAfterOneQuestion (#330): clipboard search is a SensitiveRead tool, asked with
// the question the host writes. Ctrl+D refuses the first program's read and the model hears the decline. Ctrl+Enter
// allows the second, and the copied text reaches the model in that turn only: the next turn's request holds the stub.
func TestJourneyAIProgramReadsClipboardHistoryAfterOneQuestion(t *testing.T) {
	copied := uniqueClipboardText(aiClipboardQuery)
	question := clipboardSearchQuestion(aiClipboardQuery)
	app, fake := launchSignedInWithScript(t, "", scriptOf(
		programTurn(t, "call_clipboard_refused", searchClipboard(aiClipboardQuery), aiClipboardRefused),
		programTurn(t, "call_clipboard_read", searchClipboard(aiClipboardQuery), aiClipboardRead),
		answerTurn(aiClipboardLater),
	))
	must(t, app.ClipboardSet(copied))
	openRootCommand(t, app, "Clipboard History", "Search Clipboard History")
	waitForRow(t, app, copied, clipWait)
	hidePalette(t, app)

	askFirstQuestion(t, app, "What did I copy about the rig")
	waitForApproval(t, app, question)
	shoot(t, app, "ai-clipboard-1-asks")
	refuseApproval(t, app)
	waitForTurnEnd(t, app, aiClipboardRefused)
	modelReceived(t, fake, "the user declined")
	if strings.Contains(lastProgramResult(t, fake), copied) {
		t.Fatal("the refused read sent the copied text to the model")
	}

	askFollowUp(t, app, "Try again, I will allow it")
	waitForApproval(t, app, question)
	allowApproval(t, app)
	waitForTurnEnd(t, app, aiClipboardRead)
	modelReceived(t, fake, copied)
	shoot(t, app, "ai-clipboard-2-read-after-one-question")

	askFollowUp(t, app, "What else?")
	waitForTurnEnd(t, app, aiClipboardLater)
	if later := lastProgramResult(t, fake); strings.Contains(later, copied) || !strings.Contains(later, "[private result hidden]") {
		t.Fatalf("the next turn replays the private read: %q", tailOf(later, 600))
	}
	modelNeverReceived(t, fake, aiClipboardRead)
	shoot(t, app, "ai-clipboard-3-next-turn-keeps-a-stub")
}
