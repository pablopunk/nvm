//go:build rig

package rigtest

import "testing"

const (
	aiDisclosureRefused = "DISCLOSURE-REFUSED-MARK"
	aiDisclosureQuery   = "rig disclosure"
	// aiDisclosureLabel opens the question of a write that can keep private data the turn read.
	aiDisclosureLabel = "Discloses private data this chat read"
)

// saveFoundClipboardItemAsNote finds the newest history item that holds query and saves its text as a new note.
func saveFoundClipboardItemAsNote(query string) string {
	return `found, err := ctx.Tools().Call("nevermind.clipboard", "search-clipboard", map[string]any{"query": "` + query + `"})
if err != nil {
	return nil, err
}
item := found.([]any)[0].(map[string]any)
return ctx.Notes().CreateWith(fmt.Sprintf("# Found\n%v", item["text"]))`
}

// TestJourneyAIPrivateTurnAsksBeforeSavingANote: a program reads the clipboard history, which the user allows, and then
// saves what it found as a note. The turn read private data, so the note write, which runs unasked in other turns,
// asks with a question that says it may disclose that data. Ctrl+D refuses it, the model hears the decline, and the
// next turn's request carries neither the item nor the private turn's answer.
func TestJourneyAIPrivateTurnAsksBeforeSavingANote(t *testing.T) {
	canary := uniqueClipboardText(aiDisclosureQuery)
	app, fake := launchSignedInWithScript(t, "", scriptOf(
		programTurn(t, "call_note_after_read", saveFoundClipboardItemAsNote(aiDisclosureQuery), aiDisclosureRefused),
		answerTurn(aiCopyLater),
	))
	must(t, app.ClipboardSet(canary))
	openRootCommand(t, app, "Clipboard History", "Search Clipboard History")
	waitForRow(t, app, canary, clipWait)
	hidePalette(t, app)

	askFirstQuestion(t, app, "Save my rig disclosure clip as a note")
	waitForApproval(t, app, clipboardSearchQuestion(aiDisclosureQuery))
	allowApproval(t, app)
	waitForApproval(t, app, aiDisclosureLabel)
	shoot(t, app, "ai-private-turn-1-note-asks-as-a-disclosure")
	refuseApproval(t, app)
	waitForTurnEnd(t, app, aiDisclosureRefused)
	modelReceived(t, fake, "the user declined")

	askFollowUp(t, app, "What happened?")
	waitForTurnEnd(t, app, aiCopyLater)
	modelNeverReceivedAfter(t, fake, 2, canary)
	modelNeverReceived(t, fake, aiDisclosureRefused)
	shoot(t, app, "ai-private-turn-2-next-turn-keeps-stubs")
}
