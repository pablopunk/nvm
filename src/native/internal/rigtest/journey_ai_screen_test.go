//go:build rig

package rigtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/fixtures"
)

// The screen journey asks the built-in AI what another app's window shows. The rig's X11 desktop can capture one
// window by its ID, and the rig ships the OCR models next to the app, so read_screen is offered: it asks naming the
// window the palette opened over, captures only that window and gives the model its recognized text.

const (
	screenWindowTitle = "rig-screen-text"
	// screenWords are drawn large into the window; the model must receive them through the recognized text only.
	screenWords      = "ORBIT VELVET 4471"
	screenReadWord   = "VELVET"
	screenAnswered   = "SCREEN-READ-MARK"
	screenQuestion   = "Read the text on screen in feh — " + screenWindowTitle + "?"
	screenNotOffered = "No tool reads the selected text, screen or keyboard"
)

// screenScript calls read_screen, then answers.
func screenScript() []fixtures.ScriptedReply {
	call := fixtures.ToolCall{ID: "call_read_screen", Name: "read_screen", Arguments: []string{"{}"}}
	return scriptOf([]fixtures.ScriptedReply{fixtures.ToolCallReply("", call), fixtures.TextReply(screenAnswered)})
}

// TestJourneyAIReadsTheTextOfTheWindowThePaletteOpenedOver shows a picture of words in feh, below where the palette
// opens, summons the palette over it and asks what the window says. The question names feh's window; after Allow the
// model's next request holds the recognized words.
func TestJourneyAIReadsTheTextOfTheWindowThePaletteOpenedOver(t *testing.T) {
	if !ocrModelsNextToTheApp() {
		t.Skip("the OCR models are not next to the rig binary: run scripts/natives/fetch-ocr.sh before run-journeys.sh")
	}
	app, fake := launchSignedInWithScript(t, "", screenScript())
	startWordsWindow(t)

	askFirstQuestion(t, app, "What does the window behind say?")
	waitForApproval(t, app, screenQuestion)
	shoot(t, app, "ai-screen-1-asks-naming-the-window")
	if strings.Contains(strings.Join(chatRequestBodies(fake), "\n"), screenReadWord) {
		t.Fatal("the model received the window's text before the user allowed the read")
	}
	allowApproval(t, app)
	waitForTurnEnd(t, app, screenAnswered)
	shoot(t, app, "ai-screen-2-read")

	bodies := chatRequestBodies(fake)
	if first := bodies[0]; strings.Contains(first, screenNotOffered) || !strings.Contains(first, `"name":"read_screen"`) {
		t.Fatalf("the first request does not offer read_screen: %q", tailOf(first, 600))
	}
	modelReceived(t, fake, "Text recognized in the feh window", screenReadWord)
}

// ocrModelsNextToTheApp reports whether the OCR runtime and models sit in the rig binary's resources.
func ocrModelsNextToTheApp() bool {
	dir := filepath.Dir(os.Getenv("NVM_RIG_BIN"))
	for _, path := range []string{filepath.Join(dir, "ocr", "det.onnx"), filepath.Join(dir, "lib", "libonnxruntime.so")} {
		if _, err := os.Stat(path); err != nil {
			return false
		}
	}
	return true
}

// startWordsWindow draws screenWords into a picture, shows it in feh at the bottom of the display, clear of the palette,
// and gives that window the keyboard, as the user working in it would have.
func startWordsWindow(t *testing.T) {
	t.Helper()
	picture := filepath.Join(t.TempDir(), "words.png")
	if out, err := exec.Command(imageMagickConvert(), "-background", "white", "-fill", "black", "-pointsize", "64",
		"label:"+screenWords, "-bordercolor", "white", "-border", "24", picture).CombinedOutput(); err != nil {
		t.Fatalf("drawing the words: %v: %s", err, out)
	}
	display := os.Getenv("DISPLAY")
	cmd := exec.Command("feh", "--title", screenWindowTitle, "--geometry", "760x150+20+630", picture)
	cmd.Env = withDisplay(display)
	if err := cmd.Start(); err != nil {
		t.Fatalf("starting the words window: %v", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	must(t, activateWindow(display, waitForWindowID(t, display, screenWindowTitle)))
}

// imageMagickConvert is ImageMagick's drawing command: magick in version 7, convert before it.
func imageMagickConvert() string {
	if _, err := exec.LookPath("magick"); err == nil {
		return "magick"
	}
	return "convert"
}
