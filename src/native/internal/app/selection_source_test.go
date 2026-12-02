package app

import (
	"context"
	"errors"
	"testing"

	"github.com/pablopunk/nvm/native/internal/features/selection"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/windowmgmt"
)

var (
	summonedEditor       = platform.WindowApp{PID: 7, BundleID: "editor", Name: "Editor"}
	summonedEditorWindow = platform.FocusTarget{Window: "0x700", PID: 7}
)

// A summon records the app the palette opened over and reads nothing: no read, no copy, no clipboard change.
func TestASummonRecordsTheAppAndReadsNothing(t *testing.T) {
	set := fake.NewSet()
	set.SelectedText.Select("private words")
	if err := set.Clipboard.WriteText("keep me"); err != nil {
		t.Fatal(err)
	}
	p := &App{ports: set.Ports()}
	p.windowFocus.store(summonRecord{target: windowmgmt.Target{PID: summonedEditor.PID, BundleID: summonedEditor.BundleID}, known: true})

	p.beginSummon()
	summon, err := p.aiSelection().Current()

	if err != nil || summon.App.PID != summonedEditor.PID || summon.App.BundleID != summonedEditor.BundleID {
		t.Fatalf("recorded %+v, %v; want the editor", summon, err)
	}
	if clip, _ := set.Clipboard.ReadText(); clip != "keep me" || len(set.SelectedText.Requests()) != 0 || set.SelectedText.AccessibleReads() != 0 {
		t.Fatalf("the summon touched the clipboard (%q) or read the selection", clip)
	}
}

// The palette's hide ends the summon: the AI sees no app to read.
func TestTheEndOfASummonForgetsTheSelectionSource(t *testing.T) {
	set := fake.NewSet()
	p := &App{ports: set.Ports()}
	p.beginSelectionSummon(summonedEditor)
	if _, err := p.aiSelection().Current(); err != nil {
		t.Fatal(err)
	}
	p.endSelectionSummon()
	if _, err := p.aiSelection().Current(); !errors.Is(err, selection.ErrNoRecordedSource) {
		t.Fatalf("Current after the hide = %v", err)
	}
}

// read_selection is offered exactly where the copy gesture Fix with AI reads through runs, on every OS.
func TestTheSelectionIsOfferedWhereTheSharedReaderRuns(t *testing.T) {
	set := fake.NewSet()
	if p := (&App{ports: set.Ports()}); p.aiSelection() == nil || !p.conversationOffers().SelectionRead {
		t.Fatal("the selection is not offered with the copy gesture")
	}
	var others []platform.Capability
	for _, capability := range platform.AllCapabilities() {
		if capability != platform.CapabilitySelectionCopy {
			others = append(others, capability)
		}
	}
	set.Capabilities = platform.NewCapabilities(others...)
	p := &App{ports: set.Ports()}
	p.beginSelectionSummon(summonedEditor)
	if p.aiSelection() != nil || p.conversationOffers().SelectionRead || p.selectionSummons != nil {
		t.Fatal("the selection is offered without the copy gesture")
	}
}

// presentedChat is a palette presented over the editor on a chat page with a draft in its composer.
func presentedChat(t *testing.T) (*App, *queuedWindow) {
	t.Helper()
	p := goldenPalette(t)
	win := &queuedWindow{visible: true}
	p.Attach(win)
	p.Push(&palette.View{Title: "Chat", SurvivesHide: true})
	p.SetQuery("draft")
	p.ports.Focus.(*fake.Focus).SetActive(platform.FocusTarget{Window: "palette", PID: 1})
	return p, win
}

// The handoff hides the palette while the read runs, then presents the same page, draft and summon again.
func TestTheHandoffLendsTheKeyboardAndPresentsTheChatAgain(t *testing.T) {
	p, win := presentedChat(t)
	p.summons().Begin(summonedEditor, summonedEditorWindow)
	summon, _ := p.summons().Current()
	shownDuringRead := true
	err := selectionHandoff{p: p}.WhileAway(context.Background(), summon, func() error {
		shownDuringRead = win.visible
		return nil
	})
	if err != nil || shownDuringRead {
		t.Fatalf("WhileAway = %v; the palette was shown during the read: %v", err, shownDuringRead)
	}
	if !win.visible || p.Top().Title != "Chat" || p.Query() != "draft" {
		t.Fatalf("after the read: shown %v, page %q, query %q", win.visible, p.Top().Title, p.Query())
	}
	if _, err := p.summons().Current(); err != nil {
		t.Fatalf("the handoff ended the summon: %v", err)
	}
}

// An allowed read goes through the shared reader: the keyboard goes to the editor's window, the copy fallback reads an
// app without Accessibility, the clipboard comes back, and the palette is presented again over the same chat.
func TestAnAllowedReadCopiesFromTheSummonedWindowAndComesBack(t *testing.T) {
	p, win := presentedChat(t)
	selected := p.ports.SelectedText.(*fake.SelectedText)
	selected.Select("typed in Slack")
	if err := p.ports.Clipboard.WriteText("keep me"); err != nil {
		t.Fatal(err)
	}
	p.summons().Begin(summonedEditor, summonedEditorWindow)
	summon, _ := p.summons().Current()

	text, err := p.summons().Read(context.Background(), summon)

	if err != nil || text != "typed in Slack" {
		t.Fatalf("Read = %q, %v", text, err)
	}
	if restored := p.ports.Focus.(*fake.Focus).Restored(); len(restored) == 0 || restored[0] != summonedEditorWindow {
		t.Fatalf("keyboard given to %v; want the editor's window first", restored)
	}
	if clip, _ := p.ports.Clipboard.ReadText(); clip != "keep me" {
		t.Fatalf("clipboard = %q; want the user's text back", clip)
	}
	if !win.visible || p.Top().Title != "Chat" || p.Query() != "draft" {
		t.Fatalf("after the read: shown %v, page %q, query %q", win.visible, p.Top().Title, p.Query())
	}
}

// A palette hidden before the read has no keyboard to lend: nothing is read and it stays hidden.
func TestAHiddenPaletteReadsNothing(t *testing.T) {
	p, win := presentedChat(t)
	p.summons().Begin(summonedEditor, summonedEditorWindow)
	summon, _ := p.summons().Current()
	win.visible = false
	ran := false
	err := selectionHandoff{p: p}.WhileAway(context.Background(), summon, func() error { ran = true; return nil })
	if !errors.Is(err, selection.ErrSummonChanged) || ran || win.visible {
		t.Fatalf("WhileAway = %v, read ran %v, shown %v", err, ran, win.visible)
	}
}
