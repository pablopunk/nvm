package selection

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

var editor = platform.SelectionSource{AppName: "Editor", AppID: "editor", PID: fixSource.PID, Window: fixSource.Window}

// targetedRig is a targeted selection over fakes. keyboardVisits says whether the keyboard can visit the source, as on
// X11, or stays with the palette, as on macOS.
type targetedRig struct {
	set      *fake.Set
	targeted *Targeted
	visits   int
}

func newTargetedRig(t *testing.T, keyboardVisits bool) *targetedRig {
	t.Helper()
	set := fake.NewSet()
	set.SelectionSources.SetCurrent(editor)
	rig := &targetedRig{set: set}
	var focus platform.Focus
	if keyboardVisits {
		focus = set.Focus
	}
	rig.targeted = NewTargeted(TargetedDeps{
		Clock: set.Clock, Clipboard: set.Clipboard, SelectedText: set.SelectedText, Paster: set.Paster, Focus: focus,
		Sources:      set.SelectionSources,
		Recorded:     func() (platform.SelectionSource, bool) { return editor, true },
		VisitSource:  func(run func() error) error { rig.visits++; return run() },
		RestoreDelay: 500 * time.Millisecond,
	})
	if err := set.Clipboard.WriteText("keep me"); err != nil {
		t.Fatal(err)
	}
	return rig
}

func TestTheKeyboardVisitsTheRecordedWindowAndTheClipboardComesBack(t *testing.T) {
	rig := newTargetedRig(t, true)
	rig.set.SelectedText.Select("this are fine")
	reading, err := rig.targeted.Read(context.Background())
	if err != nil || reading.Text != "this are fine" || reading.Source != editor {
		t.Fatalf("Read = %+v, %v", reading, err)
	}
	if restored := rig.set.Focus.Restored(); len(restored) != 1 || restored[0] != fixSource {
		t.Fatalf("focus went to %v; want the recorded window", restored)
	}
	if clip, _ := rig.set.Clipboard.ReadText(); clip != "keep me" || rig.visits != 1 {
		t.Fatalf("clipboard %q, visits %d", clip, rig.visits)
	}
}

func TestWhereThePaletteKeepsTheKeyboardOnlyAccessibilityReads(t *testing.T) {
	rig := newTargetedRig(t, false)
	rig.set.SelectedText.Select("copied text")
	reading, err := rig.targeted.Read(context.Background())
	if err != nil || reading.Text != "" || len(rig.set.SelectedText.Requests()) != 0 {
		t.Fatalf("Read = %+v, %v, copies %v; a copy would reach the palette", reading, err, rig.set.SelectedText.Requests())
	}
	rig.set.SelectedText.SelectAccessible("shared text")
	if reading, err = rig.targeted.Read(context.Background()); err != nil || reading.Text != "shared text" {
		t.Fatalf("Read = %+v, %v", reading, err)
	}
}

func TestAnotherTargetInFrontIsNeitherReadNorReplaced(t *testing.T) {
	for name, moved := range map[string]platform.SelectionSource{
		"other window":  {AppName: "Editor", AppID: "editor", PID: fixSource.PID, Window: "0x99"},
		"other app":     {AppName: "Terminal", AppID: "term", PID: 9, Window: fixSource.Window},
		"other control": {AppName: "Editor", AppID: "editor", PID: fixSource.PID, Window: fixSource.Window, Control: "c2"},
	} {
		t.Run(name, func(t *testing.T) {
			rig := newTargetedRig(t, true)
			rig.set.SelectedText.Select("text")
			if _, err := rig.targeted.Read(context.Background()); err != nil {
				t.Fatal(err)
			}
			copies := len(rig.set.SelectedText.Requests())
			rig.set.SelectionSources.SetCurrent(moved)
			if moved.Control != "" {
				rig.targeted.deps.Recorded = func() (platform.SelectionSource, bool) {
					recorded := editor
					recorded.Control = "c1"
					return recorded, true
				}
			}
			if _, err := rig.targeted.Read(context.Background()); !errors.Is(err, ErrTargetChanged) {
				t.Fatalf("Read = %v; want ErrTargetChanged", err)
			}
			if err := rig.targeted.Replace(context.Background(), "new"); err == nil {
				t.Fatal("a replacement reached another target")
			}
			if len(rig.set.SelectedText.Requests()) != copies || len(rig.set.Paster.Requests()) != 0 {
				t.Fatalf("copies %v, pastes %v after the target moved", rig.set.SelectedText.Requests(), rig.set.Paster.Requests())
			}
		})
	}
}

func TestAReplacementNeedsAReadAndAnUnchangedSelection(t *testing.T) {
	rig := newTargetedRig(t, true)
	if err := rig.targeted.Replace(context.Background(), "new"); !errors.Is(err, ErrNothingRead) {
		t.Fatalf("Replace before a read = %v; want ErrNothingRead", err)
	}
	rig.set.SelectedText.Select("this are fine")
	if _, err := rig.targeted.Read(context.Background()); err != nil {
		t.Fatal(err)
	}
	rig.set.SelectedText.Select("something else")
	if err := rig.targeted.Replace(context.Background(), "This is fine."); !errors.Is(err, ErrSelectionChanged) {
		t.Fatalf("Replace = %v; want ErrSelectionChanged", err)
	}
	if len(rig.set.Paster.Requests()) != 0 {
		t.Fatal("a changed selection was pasted over")
	}
}

func TestAReplacementPastesOverTheTextThatWasReadAndRestoresTheClipboard(t *testing.T) {
	rig := newTargetedRig(t, true)
	rig.set.SelectedText.Select("this are fine")
	if _, err := rig.targeted.Read(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := rig.targeted.Replace(context.Background(), "This is fine."); err != nil {
		t.Fatal(err)
	}
	if len(rig.set.Paster.Requests()) != 1 {
		t.Fatalf("pastes = %v; want one", rig.set.Paster.Requests())
	}
	rig.set.Clock.AwaitTimerDueIn(500 * time.Millisecond)
	rig.set.Clock.Advance(500 * time.Millisecond)
	waitClipboard(t, rig.set.Clipboard, "keep me")
	if err := rig.targeted.Replace(context.Background(), "again"); !errors.Is(err, ErrNothingRead) {
		t.Fatalf("a second replacement without a read = %v; want ErrNothingRead", err)
	}
}

func TestWhereThePaletteKeepsTheKeyboardOnlyAccessibilityReplaces(t *testing.T) {
	rig := newTargetedRig(t, false)
	rig.set.SelectedText.SelectAccessible("this are fine")
	if _, err := rig.targeted.Read(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := rig.targeted.Replace(context.Background(), "This is fine."); !errors.Is(err, ErrReplacementNotAccepted) {
		t.Fatalf("Replace = %v; want ErrReplacementNotAccepted", err)
	}
	rig.set.SelectedText.AcceptAccessibleReplacement(true)
	if err := rig.targeted.Replace(context.Background(), "This is fine."); err != nil {
		t.Fatal(err)
	}
	if got := rig.set.SelectedText.AccessibleReplacements(); len(got) != 1 || got[0] != "This is fine." || len(rig.set.Paster.Requests()) != 0 {
		t.Fatalf("accessibility replacements %v, pastes %v", got, rig.set.Paster.Requests())
	}
}
