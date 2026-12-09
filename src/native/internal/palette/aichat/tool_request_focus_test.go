package aichat

import (
	"slices"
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
	x.draft.Set(requestDraft)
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
	if x.draft.Peek() != requestDraft {
		t.Fatalf("the draft is %q after the reader; want %q", x.draft.Peek(), requestDraft)
	}
}

func expectFocused(t *testing.T, tester *ui.Tester, text, after string) {
	t.Helper()
	if !tester.Focused(text) {
		t.Fatalf("after %s the keyboard is not on %.40q; texts %q", after, text, tester.Texts())
	}
}

// followUpDraft is what the user types while the reply an Allow started still runs.
const followUpDraft = "read it once more"

// A click on Allow leaves the keyboard on the composer: the button goes away with its question, and what the user types
// while the reply runs lands in the composer instead of in a control that is gone.
func TestAClickOnAllowKeepsTheComposersKeyboard(t *testing.T) {
	q, tester := clickOnlyQuestion(t)
	expectFocused(t, tester, composerLabel, "the open chat")
	if err := tester.Click(allowTitle); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	expectFocused(t, tester, composerLabel, "a click on Allow")
	expectTypingReachesTheComposerAsTheReplyRuns(t, q, tester)
}

// Allow reached with Shift+Tab and pressed with Space gives the keyboard back to the composer as soon as its question is
// answered, not when the reply ends.
func TestAllowPressedFromTheKeyboardGivesTheComposerItsKeyboard(t *testing.T) {
	q, tester := clickOnlyQuestion(t)
	shiftTabUntilFocused(t, tester, allowTitle)
	tester.Key(0, ui.KeySpace)
	tester.Frame()
	expectTypingReachesTheComposerAsTheReplyRuns(t, q, tester)
}

func clickOnlyQuestion(t *testing.T) (*questionChat, *ui.Tester) {
	q := newQuestionChat(chat.StatusAwaiting, "q1")
	q.clickOnly = true
	q.show(chat.StatusAwaiting, "q1")
	return q, q.tester(t)
}

// shiftTabUntilFocused moves the keyboard back from the composer until text has it: the activity row's Allow comes
// before the composer, the footer's after it.
func shiftTabUntilFocused(t *testing.T, tester *ui.Tester, text string) {
	t.Helper()
	for range 12 {
		if tester.Focused(text) {
			return
		}
		tester.Key(ui.Shift, ui.KeyTab)
		tester.Frame()
	}
	t.Fatalf("Shift+Tab never reached %q", text)
}

// expectTypingReachesTheComposerAsTheReplyRuns checks that q1 was allowed, starts the reply, which takes Allow away, and
// checks that what the user types lands in the composer.
func expectTypingReachesTheComposerAsTheReplyRuns(t *testing.T, q *questionChat, tester *ui.Tester) {
	t.Helper()
	if !slices.Equal(q.allowed, []string{"q1"}) {
		t.Fatalf("Allow allowed %q; want q1", q.allowed)
	}
	q.show(chat.StatusRunning, "")
	tester.Frame()
	expectFocused(t, tester, composerLabel, "the reply Allow started")
	tester.Type(followUpDraft)
	tester.Frame()
	if q.x.draft.Peek() != followUpDraft {
		t.Fatalf("typing after Allow left the draft %q; want %q", q.x.draft.Peek(), followUpDraft)
	}
}
