package aichat

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// pageActionTitle is the chat page's own action, so Command-K has a menu to open before any question waits.
const pageActionTitle = "Rename Chat"

// questionChat is a chat page whose transcript the test changes between frames, with a host Allow that records the
// token of every question it is asked to allow. clickOnly is a system that offers no keyboard Allow.
type questionChat struct {
	x         *ExtensionChat
	spec      ExtensionChatSpec
	allowed   []string
	clickOnly bool
}

func newQuestionChat(status chat.Status, token string) *questionChat {
	q := &questionChat{x: NewExtensionChat(nil, func() time.Time { return goldenNow })}
	q.show(status, token)
	q.x.SpecFrom(func() ExtensionChatSpec { return q.spec })
	return q
}

// show makes the newest call of the transcript run, or wait on the question token.
func (q *questionChat) show(status chat.Status, token string) {
	q.spec = ExtensionChatSpec{Title: "Chat",
		Messages: []chat.Message{user("read my clipboard"),
			{Author: chat.AuthorTool, Status: status, Tool: &chat.ToolRun{CallID: "c1", Name: "read_clipboard", Label: "read_clipboard", Input: "the clipboard text", ApprovalToken: token}}},
		Allow:         func(_ search.Host, token string) { q.allowed = append(q.allowed, token) },
		KeyboardAllow: !q.clickOnly,
		Actions:       func() []search.Action { return []search.Action{{Title: pageActionTitle, Run: func(search.Host) {}}} },
	}
	q.x.SetSpec(q.spec)
}

func (q *questionChat) tester(t *testing.T) *ui.Tester {
	r := newRig(t, nil)
	r.open(q.x.View())
	tester := ui.NewTester(r.palette.View, goldenWidth, goldenHeight)
	tester.Frame()
	return tester
}

// ⌘Enter allows the question the transcript shows; Enter in the empty composer allows nothing.
func TestTheAllowShortcutAllowsAndEnterDoesNot(t *testing.T) {
	q := newQuestionChat(chat.StatusAwaiting, "q1")
	tester := q.tester(t)
	expectFocused(t, tester, composerLabel, "the open chat")
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	if len(q.allowed) != 0 {
		t.Fatalf("Enter in the empty composer allowed %q", q.allowed)
	}
	tester.Key(palette.Mod, ui.KeyEnter)
	tester.Frame()
	if len(q.allowed) != 1 || q.allowed[0] != "q1" {
		t.Fatalf("⌘Enter allowed %q; want the shown question q1", q.allowed)
	}
}

// A call that stops to ask while Command-K is open leaves the keyboard on the menu, and the menu is built again for the
// question; Escape gives the keyboard back to the composer.
func TestAQuestionThatStartsUnderCommandKKeepsTheMenusKeyboard(t *testing.T) {
	q := newQuestionChat(chat.StatusRunning, "")
	tester := q.tester(t)
	tester.Key(palette.Mod, ui.KeyK)
	tester.Frame()
	if !tester.HasText(pageActionTitle) || tester.HasText(showFullRequestTitle) {
		t.Fatalf("Command-K shows %q; want the page's menu without the request", tester.Texts())
	}
	q.show(chat.StatusAwaiting, "q1")
	tester.Frame()
	tester.Frame()
	if tester.Focused(composerLabel) {
		t.Fatal("the question took the keyboard from the open action menu")
	}
	if !tester.HasText(showFullRequestTitle) {
		t.Fatalf("the open menu shows %q; want it built again for the question", tester.Texts())
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	expectFocused(t, tester, composerLabel, "Escape from Command-K")
}
