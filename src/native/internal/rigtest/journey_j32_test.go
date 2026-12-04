//go:build rig

package rigtest

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/fixtures"
	"github.com/pablopunk/nvm/native/internal/palette"
)

// approvalWaiting is the approval row's copy (aichat's awaiting line) on this platform, beside its Allow button: the
// refuse key is the palette's modifier with D.
var approvalWaiting = "Waiting for you. " + palette.KeyLabel("⌃D") + " refuses it."

// allowKey is Allow's shortcut where the system tells a fresh press from a held key's repeat, the palette's modifier
// with Enter. X11 cannot, so on the rig it allows nothing and Allow is a click. Enter alone never allows.
const allowKey = "ctrl+Return"

// allowButtonKey starts the automation key of every Allow button: each is keyed by the question it answers.
const allowButtonKey = `"allow:`

// The words the scripted model answers with.
const (
	approvalClipboardText  = "fixture clipboard text"
	approvalAllowedAnswer  = "ALLOWED-MARK"
	approvalRefusedAnswer  = "REFUSED-MARK"
	approvalRefusedResult  = "The user did not allow this tool call."
	approvalFirstQuestion  = "Read my clipboard"
	approvalSecondQuestion = "Read it once more"
)

// chatRequestBodies returns the bodies of the chat requests the fake received, oldest first.
func chatRequestBodies(fake *FakeBackend) []string {
	var bodies []string
	for _, request := range fake.Requests() {
		if request.Path == fixtures.ChatCompletionsPath {
			bodies = append(bodies, request.Body)
		}
	}
	return bodies
}

// TestJourneyJ32ApprovalRowAllowsWithAClickAndRefusesWithCtrlD is J32: a tool that asks for approval waits in the
// chat with its Allow button and keys shown. Enter in the empty composer answers nothing, and on X11 neither does
// Ctrl+Enter, nor does Allow show it; a click on Allow allows the read, and the clipboard text reaches the model's
// next request. Ctrl+D (⌘D on macOS) refuses the next
// read, and the model's next request carries the refusal instead. The model is scripted with the fake backend's reply
// queue. list_folder never asks, so the tool is read_clipboard, which does.
func TestJourneyJ32ApprovalRowAllowsWithAClickAndRefusesWithCtrlD(t *testing.T) {
	fake := StartFakeBackend(t)
	fake.SetScript(
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "call_allow", Name: "read_clipboard", Arguments: []string{"{}"}}),
		fixtures.TextReply(approvalAllowedAnswer),
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "call_refuse", Name: "read_clipboard", Arguments: []string{"{}"}}),
		fixtures.TextReply(approvalRefusedAnswer),
	)
	app := Launch(t, Options{Backend: fake.URL})
	signInThroughAccount(t, app, fake)
	must(t, app.ClipboardSet(approvalClipboardText))
	hidePalette(t, app)
	must(t, app.SummonPalette())

	askAIFromRoot(t, app, approvalFirstQuestion)
	_, err := app.WaitFor(approvalWaiting, streamWait)
	must(t, err)
	shoot(t, app, "j32-1-awaiting")
	must(t, app.Key("Return"))
	if _, err := app.WaitFor(approvalAllowedAnswer, elementWait); err == nil || len(chatRequestBodies(fake)) != 1 {
		t.Fatal("Enter in the empty composer allowed the read")
	}
	_, err = app.WaitFor(approvalWaiting, elementWait)
	must(t, err)
	assertCtrlEnterDoesNotAllow(t, app, fake)
	clickAllow(t, app)
	assertComposerHasKeyboard(t, app, "a click on Allow")
	_, err = app.WaitFor(approvalAllowedAnswer, streamWait)
	must(t, err)
	if bodies := chatRequestBodies(fake); len(bodies) < 2 || !strings.Contains(bodies[1], approvalClipboardText) {
		t.Fatalf("after a click on Allow the model did not receive the clipboard text (%d chat requests)", len(bodies))
	}
	assertNoRow(t, app, approvalWaiting)
	assertNoRow(t, app, "Result")
	shoot(t, app, "j32-2-allowed")

	must(t, app.Type(approvalSecondQuestion))
	waitForReplyToEnd(t, app)
	must(t, app.Key("Return"))
	_, err = app.WaitFor(approvalWaiting, streamWait)
	must(t, err)
	must(t, app.Key("ctrl+d"))
	_, err = app.WaitFor(approvalRefusedAnswer, streamWait)
	must(t, err)
	if bodies := chatRequestBodies(fake); len(bodies) < 4 || !strings.Contains(bodies[3], approvalRefusedResult) {
		t.Fatalf("after ⌘D the model did not receive the refusal (%d chat requests)", len(bodies))
	}
	assertNoRow(t, app, approvalWaiting)
	assertNoRow(t, app, "Result")
	shoot(t, app, "j32-3-refused")
}

// assertCtrlEnterDoesNotAllow checks that on X11 Allow shows no shortcut and Ctrl+Enter leaves the question waiting: X11
// cannot tell a fresh press from the repeat of a key held before the palette took focus.
func assertCtrlEnterDoesNotAllow(t *testing.T, app *App, fake *FakeBackend) {
	t.Helper()
	if paletteShows(t, app, palette.KeyLabel("⌃↵")) {
		t.Fatal("Allow shows the Ctrl+Enter shortcut on X11")
	}
	requests := len(chatRequestBodies(fake))
	must(t, app.Key(allowKey))
	if _, err := app.WaitFor(approvalAllowedAnswer, elementWait); err == nil || len(chatRequestBodies(fake)) != requests {
		t.Fatal("Ctrl+Enter allowed the question on X11")
	}
	_, err := app.WaitFor(approvalWaiting, elementWait)
	must(t, err)
}

// chatComposerLabel names the chat's composer for assistive technology, and stopTitle is the footer's Stop, offered
// while a reply runs, when Enter sends nothing.
const (
	chatComposerLabel = "Message"
	stopTitle         = "Stop"
)

// assertComposerHasKeyboard fails unless the chat's composer has the keyboard, so what the user types next lands in it.
func assertComposerHasKeyboard(t *testing.T, app *App, after string) {
	t.Helper()
	tree, err := app.Tree()
	must(t, err)
	for _, node := range tree.Nodes {
		if node.ID == tree.Focus && node.Label == chatComposerLabel {
			return
		}
	}
	t.Fatalf("after %s the composer does not have the keyboard (focus %q)", after, tree.Focus)
}

// waitForReplyToEnd waits until the footer stops offering Stop, so Enter sends what is typed.
func waitForReplyToEnd(t *testing.T, app *App) {
	t.Helper()
	if !waitUntilPaletteLacks(t, app, stopTitle, streamWait) {
		t.Fatal("the reply did not end")
	}
}

// clickAllow clicks the Allow button of the waiting question with the pointer, as a user does.
func clickAllow(t *testing.T, app *App) {
	t.Helper()
	readHiddenRequest(t, app)
	button, err := waitForAllowButton(app, elementWait)
	must(t, err)
	must(t, app.ClickNode(button))
}

// waitForAllowButton polls the palette until an Allow button is drawn, and returns it.
func waitForAllowButton(app *App, timeout time.Duration) (Node, error) {
	deadline := time.Now().Add(timeout)
	for {
		tree, err := app.Tree()
		if err != nil {
			return Node{}, err
		}
		for _, node := range tree.Nodes {
			if node.Role == "button" && strings.HasPrefix(string(node.Key), allowButtonKey) {
				return node, nil
			}
		}
		if time.Now().After(deadline) {
			return Node{}, fmt.Errorf("no Allow button within %s", timeout)
		}
		time.Sleep(pollInterval)
	}
}

// requestHiddenHint is what the row says while part of a request is cut and Allow waits until the user reads it.
const requestHiddenHint = "Allow waits until you read it"

// readHiddenRequest opens the whole request with Ctrl+I and comes back, as a user must before Allow appears for a
// request the row cut.
func readHiddenRequest(t *testing.T, app *App) {
	t.Helper()
	if !paletteShows(t, app, requestHiddenHint) {
		return
	}
	must(t, app.Key("ctrl+i"))
	_, err := app.WaitFor(fullRequestReader, elementWait)
	must(t, err)
	must(t, app.Key("Escape"))
}
