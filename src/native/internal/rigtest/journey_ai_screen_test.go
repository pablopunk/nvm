//go:build rig

package rigtest

import (
	"os"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/fixtures"
)

// The screen journey asks the built-in AI what another window on the rig's X11 desktop shows. An X11 capture of one
// window holds whatever overlaps it on a server without compositing, so Linux omits the screen read: the request
// offers no read_screen tool and says the screen cannot be read, and a model that calls it anyway gets an unknown-tool
// failure, with no question and no capture.

const (
	screenAnswered   = "SCREEN-NOT-OFFERED-MARK"
	screenNotReadAs  = "No tool reads the selected text, screen or keyboard"
	screenUnregister = "read_screen is not a registered tool"
)

// screenScript calls read_screen although the request did not offer it, then answers.
func screenScript() []fixtures.ScriptedReply {
	call := fixtures.ToolCall{ID: "call_read_screen", Name: "read_screen", Arguments: []string{"{}"}}
	return scriptOf([]fixtures.ScriptedReply{fixtures.ToolCallReply("", call), fixtures.TextReply(screenAnswered)})
}

// TestJourneyAIDoesNotOfferTheScreenWhereItCannotBeRead opens the palette over a floating note, a window the rig box
// has, and asks what the window behind says.
func TestJourneyAIDoesNotOfferTheScreenWhereItCannotBeRead(t *testing.T) {
	app, fake := launchSignedInWithScript(t, "", screenScript())
	createNoteWith(t, app, "a note in front")
	display := os.Getenv("DISPLAY")
	must(t, activateWindow(display, waitForWindowID(t, display, j21FloatingTitle)))

	askFirstQuestion(t, app, "What does the window behind say?")
	waitForTurnEnd(t, app, screenAnswered)
	shoot(t, app, "ai-screen-not-offered")

	bodies := chatRequestBodies(fake)
	if len(bodies) == 0 {
		t.Fatal("the fake backend received no chat request")
	}
	if first := bodies[0]; !strings.Contains(first, screenNotReadAs) || strings.Contains(first, `"name":"read_screen"`) {
		t.Fatalf("the first request offers read_screen or does not say the screen cannot be read: %q", tailOf(first, 600))
	}
	modelReceived(t, fake, screenUnregister)
}
