//go:build rig

package rigtest

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pablopunk/nvm/native/internal/fixtures"
)

// The selection journey asks the built-in AI about text selected in mousepad, an app that exposes no selection to
// Accessibility on X11, so the read goes through the copy gesture Fix with AI uses. The question names the app; after
// a click on Allow the palette hands the keyboard back to mousepad, copies the selection, puts the user's clipboard
// back and comes back over the same chat with the keyboard in its composer, where a follow-up question is typed.

const (
	selectionFile      = "selection.txt"
	selectionWindow    = "selection\\.txt"
	selectionInput     = "this are my selected sentence"
	selectionClipboard = "rig clipboard kept by the selection read"
	selectionAsked     = "Read the text selected in"
	selectionAnswered  = "SELECTION-READ-MARK"
	selectionFollowUp  = "FOLLOW-UP-MARK"
)

// selectionScript calls read_selection, answers, then answers the follow-up question.
func selectionScript() []fixtures.ScriptedReply {
	call := fixtures.ToolCall{ID: "call_read_selection", Name: "read_selection", Arguments: []string{"{}"}}
	return scriptOf(
		[]fixtures.ScriptedReply{fixtures.ToolCallReply("", call), fixtures.TextReply(selectionAnswered)},
		answerTurn(selectionFollowUp),
	)
}

// TestJourneyAIReadsTheSelectionOfAnAppWithoutAccessibility is the journey described above.
func TestJourneyAIReadsTheSelectionOfAnAppWithoutAccessibility(t *testing.T) {
	app, fake := launchSignedInWithScript(t, "", selectionScript())
	must(t, app.ClipboardSet(selectionClipboard))
	file := filepath.Join(t.TempDir(), selectionFile)
	writeFile(t, file, selectionInput+"\n", 0o644)
	display := os.Getenv("DISPLAY")
	startEditor(t, file)
	window := waitForWindowMatching(t, display, selectionWindow)
	focusEditor(t, display, window)
	must(t, editorKey(display, "ctrl+a"))

	askFirstQuestion(t, app, "Is my selected text alright?")
	waitForApproval(t, app, selectionAsked)
	modelNeverReceived(t, fake, selectionInput)
	shoot(t, app, "ai-selection-1-asked")

	allowApproval(t, app)
	waitForTurnEnd(t, app, selectionAnswered)
	modelReceived(t, fake, selectionInput)
	waitClipboardEquals(t, app, selectionClipboard)
	_, err := app.WaitPalette(elementWait, "presented again with the keyboard", isVisibleAndFocused)
	must(t, err)
	shoot(t, app, "ai-selection-2-read")

	askFollowUp(t, app, "Thanks")
	waitForTurnEnd(t, app, selectionFollowUp)
	shoot(t, app, "ai-selection-3-same-chat")
}
