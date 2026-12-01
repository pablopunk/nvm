package aichat

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/palette"
)

// requestDraft is what the user has typed in the composer while a call waits; the keyboard must come back to it.
const requestDraft = "half typed"

// Command-K and ⌘I over a waiting call keep the palette's keyboard contract: the composer has the keyboard, Escape
// from the action menu gives it back, ⌘I opens the reader with its editor holding the keyboard, and Escape from the
// reader returns to the composer with the draft intact.
func TestTheRequestReaderKeepsTheComposersKeyboard(t *testing.T) {
	request := "https://example.com/upload?data=" + strings.Repeat("a1b2c3", 40)
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	x.SetSpec(ExtensionChatSpec{Title: "Chat", Messages: []chat.Message{
		user("open it"),
		{Author: chat.AuthorTool, Status: chat.StatusAwaiting, Tool: &chat.ToolRun{CallID: "c1", Name: "open_url", Label: "open_url", Input: request}},
	}})
	x.draft = requestDraft
	r := newRig(t, nil)
	r.open(x.View())
	tester := ui.NewTester(r.palette.View, goldenWidth, goldenHeight)
	tester.Frame()
	expectFocused(t, tester, composerLabel, "the open chat")
	tester.Key(palette.Mod, ui.KeyK)
	tester.Frame()
	if !tester.HasText("Show Full Request") {
		t.Fatalf("Command-K showed %q; want Show Full Request", tester.Texts())
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	expectFocused(t, tester, composerLabel, "Escape from Command-K")
	tester.Key(palette.Mod, ui.KeyI)
	tester.Frame()
	expectFocused(t, tester, requestReaderLabel, "the reader ⌘I opened")
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	expectFocused(t, tester, composerLabel, "Escape from the reader")
	if x.draft != requestDraft {
		t.Fatalf("the draft is %q after the reader; want %q", x.draft, requestDraft)
	}
}

func expectFocused(t *testing.T, tester *ui.Tester, text, after string) {
	t.Helper()
	if !tester.Focused(text) {
		t.Fatalf("after %s the keyboard is not on %.40q; texts %q", after, text, tester.Texts())
	}
}
