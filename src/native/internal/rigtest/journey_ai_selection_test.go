//go:build rig

package rigtest

import (
	"os"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/fixtures"
)

// The selection journey asks the built-in AI about text selected in another window on the rig's X11 desktop. X11 has
// no check that the focused field is not a password field before a copy, so this computer omits the guarded
// selection read: the request offers no read_selection tool and says the selected text cannot be read, and a model
// that calls it anyway gets an unknown-tool failure, with no question and no text read.

const (
	selectionInput     = "this are my selected sentence"
	selectionAnswered  = "SELECTION-NOT-OFFERED-MARK"
	selectionNotReadAs = "No tool reads the selected text"
)

// selectionScript calls read_selection although the request did not offer it, then answers.
func selectionScript() []fixtures.ScriptedReply {
	call := fixtures.ToolCall{ID: "call_read_selection", Name: "read_selection", Arguments: []string{"{}"}}
	return scriptOf([]fixtures.ScriptedReply{fixtures.ToolCallReply("", call), fixtures.TextReply(selectionAnswered)})
}

// TestJourneyAIDoesNotOfferTheSelectionWhereItCannotBeRead selects the text of a floating note, a window the rig box
// has, opens the palette over it and asks about the selection.
func TestJourneyAIDoesNotOfferTheSelectionWhereItCannotBeRead(t *testing.T) {
	app, fake := launchSignedInWithScript(t, "", selectionScript())
	createNoteWith(t, app, selectionInput)
	display := os.Getenv("DISPLAY")
	note := waitForWindowID(t, display, j21FloatingTitle)
	must(t, activateWindow(display, note))
	must(t, app.Key("ctrl+a"))

	askFirstQuestion(t, app, "Is my selected text alright?")
	waitForTurnEnd(t, app, selectionAnswered)
	shoot(t, app, "ai-selection-not-offered")

	bodies := chatRequestBodies(fake)
	if len(bodies) == 0 {
		t.Fatal("the fake backend received no chat request")
	}
	if first := bodies[0]; !strings.Contains(first, selectionNotReadAs) || strings.Contains(first, `"name":"read_selection"`) {
		t.Fatalf("the first request offers read_selection or does not say the selection cannot be read: %q", tailOf(first, 600))
	}
	modelReceived(t, fake, "read_selection is not a registered tool")
	modelNeverReceived(t, fake, selectionInput)
}
