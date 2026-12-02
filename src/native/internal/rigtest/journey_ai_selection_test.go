//go:build rig

package rigtest

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/pablopunk/nvm/native/internal/fixtures"
)

// The selection journeys ask the built-in AI about text selected in another window. The palette is summoned over that
// window, so it records the window and nothing in it; read_selection asks naming the app, the user allows it, and the
// text reaches the model through the real X11 focus and copy path. replace_selection then asks with the whole new text,
// and the allowed call pastes it over the same selection, with the clipboard the user had kept.

const (
	selectionInput      = "this are my selected sentence"
	selectionCorrected  = "This is my selected sentence."
	selectionClipboard  = "rig clipboard kept by the selection tools"
	selectionReadMark   = "SELECTION-READ-MARK"
	selectionFixedMark  = "SELECTION-REPLACED-MARK"
	selectionReadAsk    = "Read the text selected in"
	selectionReplaceAsk = "Replace the text selected in"
)

// selectionToolCall is a call of a selection tool with arguments, as the model sends it.
func selectionToolCall(t *testing.T, id, name string, arguments map[string]string) fixtures.ToolCall {
	t.Helper()
	args, err := json.Marshal(arguments)
	must(t, err)
	return fixtures.ToolCall{ID: id, Name: name, Arguments: []string{string(args)}}
}

// selectionScript reads the selection in the first turn and replaces it in the second.
func selectionScript(t *testing.T) []fixtures.ScriptedReply {
	return scriptOf(
		[]fixtures.ScriptedReply{fixtures.ToolCallReply("", selectionToolCall(t, "call_read_selection", "read_selection", map[string]string{})), fixtures.TextReply(selectionReadMark)},
		[]fixtures.ScriptedReply{fixtures.ToolCallReply("", selectionToolCall(t, "call_replace_selection", "replace_selection", map[string]string{"text": selectionCorrected})), fixtures.TextReply(selectionFixedMark)},
	)
}

// askAboutTheSelectionThenFixIt runs both turns over the window that has the selection.
// appName, when set, is the app the read must name to the model.
func askAboutTheSelectionThenFixIt(t *testing.T, app *App, fake *FakeBackend, shotPrefix, appName string) {
	t.Helper()
	askFirstQuestion(t, app, "Is my selected text alright?")
	waitForApproval(t, app, selectionReadAsk)
	shoot(t, app, shotPrefix+"-1-read-asks")
	allowApproval(t, app)
	waitForTurnEnd(t, app, selectionReadMark)
	modelReceived(t, fake, selectionInput)
	if appName != "" {
		modelReceived(t, fake, "Text selected in "+appName)
	}
	shoot(t, app, shotPrefix+"-2-read")

	askFollowUp(t, app, "Fix it")
	waitForApproval(t, app, selectionReplaceAsk)
	_, err := app.WaitFor(selectionCorrected, elementWait)
	must(t, err)
	shoot(t, app, shotPrefix+"-3-replace-asks-with-the-text")
	allowApproval(t, app)
	waitForTurnEnd(t, app, selectionFixedMark)
	modelReceived(t, fake, "Replaced the selected text.")
}

// TestJourneyAIReadsAndReplacesTheSelectionInAFloatingNote uses a floating note as the other window: the rig box has no
// third-party text editor.
func TestJourneyAIReadsAndReplacesTheSelectionInAFloatingNote(t *testing.T) {
	app, fake := launchSignedInWithScript(t, "", selectionScript(t))
	must(t, app.ClipboardSet(selectionClipboard))
	createNoteWith(t, app, selectionInput)
	display := os.Getenv("DISPLAY")
	note := waitForWindowID(t, display, j21FloatingTitle)
	must(t, activateWindow(display, note))
	must(t, app.Key("ctrl+a"))

	askAboutTheSelectionThenFixIt(t, app, fake, "ai-selection-note", "")
	waitNoteOnDisk(t, app, selectionCorrected)
	waitClipboardEquals(t, app, selectionClipboard)
	shoot(t, app, "ai-selection-note-4-replaced")
}

// TestJourneyAIReadsAndReplacesTheSelectionInMousepad is the same journey in a third-party editor, where the rig image
// has one.
func TestJourneyAIReadsAndReplacesTheSelectionInMousepad(t *testing.T) {
	if _, err := exec.LookPath("mousepad"); err != nil {
		t.Skip("this rig has no mousepad")
	}
	app, fake := launchSignedInWithScript(t, "", selectionScript(t))
	must(t, app.ClipboardSet(selectionClipboard))
	file := filepath.Join(t.TempDir(), editorFileName)
	writeFile(t, file, selectionInput+"\n", 0o644)
	display := os.Getenv("DISPLAY")
	startEditor(t, file)
	window := waitForWindowMatching(t, display, editorWindow)
	focusEditor(t, display, window)
	must(t, editorKey(display, "ctrl+a"))

	askAboutTheSelectionThenFixIt(t, app, fake, "ai-selection-editor", "Mousepad")
	saveUntilFileHolds(t, display, window, file, selectionCorrected)
	waitClipboardEquals(t, app, selectionClipboard)
}
