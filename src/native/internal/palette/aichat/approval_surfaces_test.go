package aichat

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/palette"
)

// Command-K never offers Allow. A call that goes from running to waiting while the menu is open, with Enter pressed on
// the menu's chosen row, allows nothing.
func TestEnterInCommandKNeverAllows(t *testing.T) {
	q := newQuestionChat(chat.StatusRunning, "")
	tester := q.tester(t)
	tester.Key(palette.Mod, ui.KeyK)
	tester.Frame()
	q.show(chat.StatusAwaiting, "q1")
	tester.Key(0, ui.KeyEnter)
	tester.Frame()
	tester.Frame()
	if len(q.allowed) != 0 {
		t.Fatalf("Enter in Command-K allowed %q", q.allowed)
	}
	for _, action := range q.x.actions() {
		if action.Title == allowTitle {
			t.Fatal("Command-K offers Allow")
		}
	}
}

// A click on the activity row's Allow drawn for one question never allows the question that took its place before the
// click arrived: each question's Allow is its own control.
func TestARowAllowPressedForOneQuestionNeverAllowsTheNext(t *testing.T) {
	q := newQuestionChat(chat.StatusAwaiting, "q1")
	tester := q.tester(t)
	if err := tester.Click(allowTitle); err != nil {
		t.Fatal(err)
	}
	q.show(chat.StatusAwaiting, "q2")
	tester.Frame()
	if slices.Contains(q.allowed, "q2") {
		t.Fatalf("the Allow drawn for q1 allowed q2: %q", q.allowed)
	}
}

// The footer's Allow is bound to the question it showed and keyed by it: a click allows that question's token, and the
// Allow of the next question is another control.
func TestTheFooterAllowAnswersTheQuestionItShowed(t *testing.T) {
	var sent, allowed []string
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	x.SetSpec(awaitingToolSpec(&sent, &allowed))
	shown := x.primaryKey()
	next := awaitingToolSpec(&sent, &allowed)
	next.Messages[1].Tool.ApprovalToken = "q2"
	x.SetSpec(next)
	x.footerPrimary()
	if len(allowed) != 1 || allowed[0] != "q1" {
		t.Fatalf("the footer drawn for q1 allowed %q; want q1, which the host refuses once q2 waits", allowed)
	}
	if again := x.primaryKey(); again.Identity == shown.Identity {
		t.Fatalf("the footer Allow of q2 has the identity of q1's: %q", again.Identity)
	}
}

// ⌘Enter allows only from an empty composer: with text typed or a picture attached it does nothing, and the footer
// offers Send.
func TestTheAllowShortcutDoesNothingWithADraft(t *testing.T) {
	for name, fill := range map[string]func(*ExtensionChat, *ui.Tester){
		"typed": func(_ *ExtensionChat, tester *ui.Tester) { tester.Type("not yet") },
		"attached": func(x *ExtensionChat, _ *ui.Tester) {
			x.attached.Set(chat.Attachments{Images: []chat.Image{{Name: "a.png", MimeType: "image/png", Data: "AA=="}}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			q := newQuestionChat(chat.StatusAwaiting, "q1")
			tester := q.tester(t)
			fill(q.x, tester)
			tester.Frame()
			tester.Key(palette.Mod, ui.KeyEnter)
			tester.Frame()
			if len(q.allowed) != 0 {
				t.Fatalf("⌘Enter with a draft allowed %q", q.allowed)
			}
			if hint := q.x.primaryKey(); hint == nil || hint.Title != "Send" {
				t.Fatalf("the footer offers %+v with a draft; want Send", hint)
			}
		})
	}
}

// ⌘Enter answers the question whose Allow the user saw, even when another question starts to wait in the frame the key
// arrives in, so the host refuses it rather than allow a question nobody saw.
func TestTheAllowShortcutAnswersTheQuestionOnScreen(t *testing.T) {
	q := newQuestionChat(chat.StatusAwaiting, "q1")
	tester := q.tester(t)
	q.show(chat.StatusAwaiting, "q2")
	tester.Key(palette.Mod, ui.KeyEnter)
	tester.Frame()
	if len(q.allowed) != 1 || q.allowed[0] != "q1" {
		t.Fatalf("⌘Enter allowed %q; want q1, the question on screen", q.allowed)
	}
}

// Holding ⌘Enter allows one question: its auto-repeat is no press, so it never allows the question that waits next.
// A fresh press allows that one.
func TestAHeldAllowShortcutAllowsOneQuestion(t *testing.T) {
	q := newQuestionChat(chat.StatusAwaiting, "q1")
	tester := q.tester(t)
	tester.HoldModifiers(palette.Mod)
	tester.Key(palette.Mod, ui.KeyEnter)
	tester.Frame()
	q.show(chat.StatusAwaiting, "q2")
	tester.Frame()
	tester.KeyRepeat(palette.Mod, ui.KeyEnter)
	tester.Frame()
	if !slices.Equal(q.allowed, []string{"q1"}) {
		t.Fatalf("a held ⌘Enter allowed %q; want only q1", q.allowed)
	}
	tester.Key(palette.Mod, ui.KeyEnter)
	tester.Frame()
	if !slices.Equal(q.allowed, []string{"q1", "q2"}) {
		t.Fatalf("a fresh ⌘Enter allowed %q; want q1 then q2", q.allowed)
	}
}

// Where the system cannot tell a fresh press from a held key's repeat, Allow is a click: ⌘Enter allows nothing, and
// neither the row nor the footer shows a key for Allow.
func TestWithoutKeyboardAllowOnlyAClickAllows(t *testing.T) {
	q := newQuestionChat(chat.StatusAwaiting, "q1")
	q.clickOnly = true
	q.show(chat.StatusAwaiting, "q1")
	tester := q.tester(t)
	tester.Key(palette.Mod, ui.KeyEnter)
	tester.Frame()
	if len(q.allowed) != 0 {
		t.Fatalf("⌘Enter allowed %q without a keyboard Allow", q.allowed)
	}
	if hint := q.x.primaryKey(); hint == nil || hint.Title != allowTitle || hint.Key != "" {
		t.Fatalf("the footer offers %+v; want Allow with no key", hint)
	}
	if tester.HasText(palette.KeyLabel(allowKeyLabel)) {
		t.Fatal("the chat shows Allow's shortcut without a keyboard Allow")
	}
	if err := tester.Click(allowTitle); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !slices.Equal(q.allowed, []string{"q1"}) {
		t.Fatalf("a click on Allow allowed %q; want q1", q.allowed)
	}
}
