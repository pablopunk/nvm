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
	summon, err := p.aiSelection().Current(context.Background())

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
	if _, err := p.aiSelection().Current(context.Background()); err != nil {
		t.Fatal(err)
	}
	p.endSelectionSummon()
	if _, err := p.aiSelection().Current(context.Background()); !errors.Is(err, selection.ErrNoRecordedSource) {
		t.Fatalf("Current after the hide = %v", err)
	}
}

// read_selection is offered only where the guarded read runs: the copy gesture, the guarded native checks and a
// clipboard change counter.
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
	summon, _ := p.summons().Current(context.Background())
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
	if _, err := p.summons().Current(context.Background()); err != nil {
		t.Fatalf("the handoff ended the summon: %v", err)
	}
}

// An allowed read goes through the shared reader: the keyboard goes to the editor's window, the copy fallback reads an
// app without Accessibility, the clipboard comes back, and the palette is presented again over the same chat.
func TestAnAllowedReadCopiesFromTheSummonedWindowAndComesBack(t *testing.T) {
	p, win := presentedChat(t)
	selected := p.ports.SelectedText.(*fake.SelectedText)
	selected.Select("typed in Slack")
	p.ports.Windows.(*fake.WindowManager).AddWindow(fake.SimWindow{PID: summonedEditor.PID, BundleID: summonedEditor.BundleID, Title: "Draft"})
	if err := p.ports.Clipboard.WriteText("keep me"); err != nil {
		t.Fatal(err)
	}
	p.summons().Begin(summonedEditor, summonedEditorWindow)
	summon, _ := p.summons().Current(context.Background())

	text, err := p.summons().Read(context.Background(), summon)

	if err != nil || text != "typed in Slack" {
		t.Fatalf("Read = %q, %v", text, err)
	}
	if targets := selected.GuardedTargets(); len(targets) == 0 || targets[0] != (platform.SelectionTarget{PID: 7, Window: summon.Window}) {
		t.Fatalf("guarded targets = %v; want the editor's named window", targets)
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
	summon, _ := p.summons().Current(context.Background())
	win.visible = false
	ran := false
	err := selectionHandoff{p: p}.WhileAway(context.Background(), summon, func() error { ran = true; return nil })
	if !errors.Is(err, selection.ErrSummonChanged) || ran || win.visible {
		t.Fatalf("WhileAway = %v, read ran %v, shown %v", err, ran, win.visible)
	}
}

// Finding 3: a computer without the guarded read, such as X11, or a clipboard without a change counter, offers no
// read_selection, in the tools and in the prompt alike, while Fix with AI keeps its copy gesture.
func TestTheSelectionIsNotOfferedWithoutTheGuardedRead(t *testing.T) {
	set := fake.NewSet()
	var others []platform.Capability
	for _, capability := range platform.AllCapabilities() {
		if capability != platform.CapabilitySelectionGuardedRead {
			others = append(others, capability)
		}
	}
	set.Capabilities = platform.NewCapabilities(others...)
	p := &App{ports: set.Ports()}
	p.beginSelectionSummon(summonedEditor)
	if p.aiSelection() != nil || p.conversationOffers().SelectionRead || p.selectionSummons != nil {
		t.Fatal("the selection is offered without the guarded read")
	}

	set = fake.NewSet()
	ports := set.Ports()
	ports.Clipboard = counterlessClipboard{set.Clipboard}
	if p := (&App{ports: ports}); p.aiSelection() != nil || p.conversationOffers().SelectionRead {
		t.Fatal("the selection is offered with a clipboard that has no change counter")
	}
}

// counterlessClipboard hides every optional extension of the fake clipboard, its change counter among them.
type counterlessClipboard struct{ platform.Clipboard }

// Finding 5: a read whose summon was replaced before the UI thread hides the palette never hides the new one.
func TestAReadForAReplacedSummonNeverHidesThePalette(t *testing.T) {
	p, win := presentedChat(t)
	p.summons().Begin(summonedEditor, summonedEditorWindow)
	stale, _ := p.summons().Current(context.Background())
	p.summons().Begin(summonedEditor, summonedEditorWindow)
	ran := false
	err := selectionHandoff{p: p}.WhileAway(context.Background(), stale, func() error { ran = true; return nil })
	if !errors.Is(err, selection.ErrSummonChanged) || ran || !win.visible {
		t.Fatalf("WhileAway = %v, read ran %v, shown %v; want refused with the palette still shown", err, ran, win.visible)
	}
}

// Finding 5: a cancelled read never hides the palette.
func TestACancelledReadNeverHidesThePalette(t *testing.T) {
	p, win := presentedChat(t)
	p.summons().Begin(summonedEditor, summonedEditorWindow)
	summon, _ := p.summons().Current(context.Background())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ran := false
	err := selectionHandoff{p: p}.WhileAway(ctx, summon, func() error { ran = true; return nil })
	if err == nil || ran || !win.visible {
		t.Fatalf("WhileAway = %v, read ran %v, shown %v; want refused with the palette still shown", err, ran, win.visible)
	}
}

// The question names the app by the name the summon's capture read, as the user knows it, not by its bundle ID, even
// where the focused-window lookup names no app, as the macOS helper's `focused` does not.
func TestTheSelectionQuestionNamesTheAppByItsDisplayName(t *testing.T) {
	set := fake.NewSet()
	p := &App{ports: set.Ports()}
	withoutFocusPort(p)
	set.Windows.AddWindow(fake.SimWindow{PID: 7, BundleID: "com.ardia.browser", AppName: "Ardia", Title: "Personal"})
	set.Windows.FailNext("FocusedWindow", &platform.WindowError{Code: platform.WindowErrorFailed})

	p.captureWindowFocus()
	p.beginSummon()
	summon, err := p.aiSelection().Current(context.Background())

	if err != nil || summon.DisplayName() != "Ardia" {
		t.Fatalf("the question names %q (%v); want Ardia", summon.DisplayName(), err)
	}
}
