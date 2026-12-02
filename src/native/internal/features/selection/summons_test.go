package selection

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

var (
	editorApp    = platform.WindowApp{PID: 7, BundleID: "editor", Name: "Editor"}
	editorWindow = platform.FocusTarget{Window: "0x700", PID: 7}
	paletteFocus = platform.FocusTarget{Window: "0x100", PID: 1}
)

// recordingHandoff stands in for the palette: it records each step of a handoff and the window that had the keyboard
// when the read ran. refuse makes it refuse as a palette that is no longer presented does.
type recordingHandoff struct {
	focus  *fake.Focus
	steps  []string
	refuse bool
	during func()
}

func (h *recordingHandoff) WhileAway(_ context.Context, _ Summon, read func() error) error {
	if h.refuse {
		return ErrSummonChanged
	}
	h.steps = append(h.steps, "lent")
	if h.during != nil {
		h.during()
	}
	err := read()
	h.steps = append(h.steps, "reclaimed")
	h.focus.SetActive(paletteFocus)
	return err
}

// nameEditorWindow names the editor's focused window, as the window system does when the question is asked.
func nameEditorWindow(_ context.Context, summon Summon) Summon {
	summon.Window, summon.WindowTitle = "7:700", "Draft.txt"
	return summon
}

// summonsRig is summons over the engine Fix with AI uses, with the palette holding the keyboard.
type summonsRig struct {
	set     *fake.Set
	handoff *recordingHandoff
	summons *Summons
}

func newSummonsRig(t *testing.T) summonsRig {
	t.Helper()
	set := fake.NewSet()
	set.Focus.SetActive(paletteFocus)
	engine := New(Deps{Clock: set.Clock, Clipboard: set.Clipboard, SelectedText: set.SelectedText, Focus: set.Focus,
		Source: func() platform.FocusTarget { return editorWindow }})
	engine.reader.marker = func() string { return "__MARKER__" }
	handoff := &recordingHandoff{focus: set.Focus}
	summons := NewSummons(engine, handoff, nameEditorWindow)
	summons.Begin(editorApp, editorWindow)
	return summonsRig{set: set, handoff: handoff, summons: summons}
}

func (r summonsRig) read(t *testing.T) (string, error) {
	t.Helper()
	summon, err := r.summons.Current(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return r.summons.Read(context.Background(), summon)
}

// A summon records the app and reads nothing: no gesture, no accessibility read, no clipboard change.
func TestASummonRecordsTheAppAndReadsNothing(t *testing.T) {
	r := newSummonsRig(t)
	_ = r.set.Clipboard.WriteText("keep me")
	summon, err := r.summons.Current(context.Background())
	if err != nil || summon.App != editorApp || summon.Source != editorWindow || summon.DisplayName() != "Editor" {
		t.Fatalf("Current = %+v, %v", summon, err)
	}
	if r.set.SelectedText.AccessibleReads() != 0 || len(r.set.SelectedText.Requests()) != 0 || len(r.handoff.steps) != 0 {
		t.Fatal("the summon read the selection")
	}
}

// An app that exposes its selection is read through Accessibility after the keyboard went back to it, and the palette
// takes the keyboard back after.
func TestAReadHandsTheKeyboardToTheSourceAndReadsAccessibility(t *testing.T) {
	r := newSummonsRig(t)
	_ = r.set.Clipboard.WriteText("keep me")
	r.set.SelectedText.SelectAccessible("from accessibility")
	text, err := r.read(t)
	if err != nil || text != "from accessibility" {
		t.Fatalf("Read = %q, %v", text, err)
	}
	if !slices.Equal(r.handoff.steps, []string{"lent", "reclaimed"}) {
		t.Fatalf("handoff steps %v", r.handoff.steps)
	}
	if restored := r.set.Focus.Restored(); len(restored) != 1 || restored[0] != editorWindow {
		t.Fatalf("keyboard given to %v; want the editor's window", restored)
	}
	if len(r.set.SelectedText.Requests()) != 0 {
		t.Fatal("a copy was sent although Accessibility answered")
	}
	if clip, _ := r.set.Clipboard.ReadText(); clip != "keep me" {
		t.Fatalf("clipboard = %q", clip)
	}
}

// The Slack case: the app does not expose its selection, so the copy gesture reads it, and the clipboard comes back.
func TestAReadFallsBackToTheCopyAndRestoresTheClipboard(t *testing.T) {
	r := newSummonsRig(t)
	_ = r.set.Clipboard.WriteText("keep me")
	r.set.SelectedText.Select("typed in Slack")
	text, err := r.read(t)
	if err != nil || text != "typed in Slack" {
		t.Fatalf("Read = %q, %v", text, err)
	}
	if r.set.SelectedText.AccessibleReads() != 1 || len(r.set.SelectedText.Requests()) != 1 {
		t.Fatalf("accessibility reads %d, copies %d; want one of each", r.set.SelectedText.AccessibleReads(), len(r.set.SelectedText.Requests()))
	}
	if clip, _ := r.set.Clipboard.ReadText(); clip != "keep me" {
		t.Fatalf("clipboard = %q, want the user's text back", clip)
	}
	if !slices.Equal(r.handoff.steps, []string{"lent", "reclaimed"}) {
		t.Fatalf("handoff steps %v", r.handoff.steps)
	}
}

// A password field is refused before any copy, and the palette still takes the keyboard back.
func TestAPasswordFieldIsRefusedWithoutACopy(t *testing.T) {
	r := newSummonsRig(t)
	r.set.SelectedText.Select("hunter2")
	r.set.SelectedText.Protect(true)
	text, err := r.read(t)
	if !errors.Is(err, ErrProtectedField) || text != "" {
		t.Fatalf("Read = %q, %v; want ErrProtectedField", text, err)
	}
	if len(r.set.SelectedText.Requests()) != 0 || !slices.Equal(r.handoff.steps, []string{"lent", "reclaimed"}) {
		t.Fatalf("copies %v, handoff %v", r.set.SelectedText.Requests(), r.handoff.steps)
	}
}

// A question asked in an ended or later summon reads nothing and gives the keyboard nowhere.
func TestAnEndedOrChangedSummonReadsNothing(t *testing.T) {
	for name, change := range map[string]func(*Summons){
		"ended": func(s *Summons) { s.End() },
		"changed": func(s *Summons) {
			s.Begin(platform.WindowApp{PID: 9, Name: "Terminal"}, platform.FocusTarget{Window: "0x900", PID: 9})
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newSummonsRig(t)
			r.set.SelectedText.Select("from summon A")
			summon, err := r.summons.Current(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			change(r.summons)
			if text, err := r.summons.Read(context.Background(), summon); !errors.Is(err, ErrSummonChanged) || text != "" {
				t.Fatalf("Read = %q, %v; want ErrSummonChanged", text, err)
			}
			if len(r.handoff.steps) != 0 || len(r.set.SelectedText.Requests()) != 0 || r.set.SelectedText.AccessibleReads() != 0 {
				t.Fatalf("handoff %v; the selection was read", r.handoff.steps)
			}
		})
	}
}

// A summon that ends while the keyboard is away drops what was read.
func TestASummonEndedDuringTheReadDropsTheText(t *testing.T) {
	r := newSummonsRig(t)
	r.set.SelectedText.SelectAccessible("late words")
	r.handoff.during = r.summons.End
	if text, err := r.read(t); !errors.Is(err, ErrSummonChanged) || text != "" {
		t.Fatalf("Read = %q, %v; want ErrSummonChanged", text, err)
	}
	if r.set.SelectedText.AccessibleReads() != 0 {
		t.Fatal("the read ran after its summon ended")
	}
}

// A palette that is no longer presented refuses the handoff, and nothing is read.
func TestARefusedHandoffReadsNothing(t *testing.T) {
	r := newSummonsRig(t)
	r.set.SelectedText.SelectAccessible("words")
	r.handoff.refuse = true
	if _, err := r.read(t); !errors.Is(err, ErrSummonChanged) {
		t.Fatalf("Read error = %v; want ErrSummonChanged", err)
	}
	if r.set.SelectedText.AccessibleReads() != 0 {
		t.Fatal("the selection was read without the keyboard")
	}
}

// Without a recorded app there is no summon to ask about.
func TestASummonWithoutAnAppIsNotOffered(t *testing.T) {
	summons := NewSummons(nil, nil, nil)
	if _, err := summons.Current(context.Background()); !errors.Is(err, ErrNoRecordedSource) {
		t.Fatalf("Current without a summon = %v", err)
	}
	summons.Begin(platform.WindowApp{}, platform.FocusTarget{})
	if _, err := summons.Current(context.Background()); !errors.Is(err, ErrNoRecordedSource) {
		t.Fatalf("Current over no app = %v", err)
	}
}

// The namer names the window for the question.
func TestTheNamerNamesTheWindow(t *testing.T) {
	summons := NewSummons(nil, nil, func(_ context.Context, s Summon) Summon {
		s.WindowTitle = "Draft.txt"
		return s
	})
	summons.Begin(editorApp, editorWindow)
	if summon, err := summons.Current(context.Background()); err != nil || summon.WindowTitle != "Draft.txt" {
		t.Fatalf("Current = %+v, %v", summon, err)
	}
}

// Finding 1: a question that could not name the window reads nothing, and neither does one for another app.
func TestAReadNeedsTheWindowAndAppTheQuestionNamed(t *testing.T) {
	r := newSummonsRig(t)
	r.set.SelectedText.SelectAccessible("private words")
	summon, err := r.summons.Current(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	unnamed := summon
	unnamed.Window = ""
	if _, err := r.summons.Read(context.Background(), unnamed); !errors.Is(err, ErrFieldUnverified) {
		t.Fatalf("Read without a window = %v; want ErrFieldUnverified", err)
	}
	otherApp := summon
	otherApp.App.PID = 8
	if _, err := r.summons.Read(context.Background(), otherApp); !errors.Is(err, ErrSummonChanged) {
		t.Fatalf("Read for another app = %v; want ErrSummonChanged", err)
	}
	if r.set.SelectedText.AccessibleReads() != 0 || len(r.handoff.steps) != 0 {
		t.Fatal("a refused read reached the app")
	}
	text, err := r.summons.Read(context.Background(), summon)
	if err != nil || text != "private words" {
		t.Fatalf("Read = %q, %v", text, err)
	}
	if targets := r.set.SelectedText.GuardedTargets(); len(targets) != 1 || targets[0] != (platform.SelectionTarget{PID: 7, Window: "7:700"}) {
		t.Fatalf("guarded targets = %v; want the named window", targets)
	}
}

// Finding 5: IsCurrent is what the handoff asks before it hides the palette.
func TestIsCurrentFollowsTheRunningSummon(t *testing.T) {
	r := newSummonsRig(t)
	summon, _ := r.summons.Current(context.Background())
	if !r.summons.IsCurrent(summon.Generation) {
		t.Fatal("the running summon is not current")
	}
	r.summons.Begin(editorApp, editorWindow)
	if r.summons.IsCurrent(summon.Generation) {
		t.Fatal("a summon replaced by a new one is still current")
	}
}
