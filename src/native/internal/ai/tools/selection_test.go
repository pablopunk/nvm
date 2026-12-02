package tools

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/features/selection"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// recordingSelection is a Selection whose source and text the test sets, and which records every read and replacement.
type recordingSelection struct {
	mu        sync.Mutex
	source    platform.SelectionSource
	known     bool
	text      string
	reads     int
	replaced  []string
	replaceOK error
}

func (s *recordingSelection) Source() (platform.SelectionSource, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.source, s.known
}

func (s *recordingSelection) Read(context.Context) (selection.Reading, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reads++
	return selection.Reading{Text: s.text, Source: s.source, Digest: selection.DigestOf(s.text)}, nil
}

func (s *recordingSelection) Replace(_ context.Context, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.replaceOK != nil {
		return s.replaceOK
	}
	s.replaced = append(s.replaced, text)
	return nil
}

var editorSource = platform.SelectionSource{AppName: "Editor", AppID: "editor", PID: 7, Window: "41"}

func newSelectionRig(t *testing.T, sel Selection) *rig {
	t.Helper()
	r := newRig(t)
	set, err := Standard(Deps{
		Home: home, FS: r.fs, Shell: r.shell, Clipboard: r.clip, Selection: sel,
		Canonicalize: func(path string) (string, error) { return path, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	r.set = set
	return r
}

// turnEvents runs the model turns, answers every question with allow, and returns the questions and the tool ends.
func (r *rig) turnEvents(allow bool, turns ...agent.ScriptedTurn) (asked []string, ends []agent.Event) {
	r.t.Helper()
	model := agent.NewScriptedModel(append(turns, agent.ScriptedTurn{Chunks: []agent.ModelChunk{{Text: "Okay."}}})...)
	setup := agent.Setup{Model: model, Tools: r.set.Tools, Policy: r.set.Policy, Clock: fake.NewClock()}
	turn := agent.Start(context.Background(), setup, []backend.Message{{Role: backend.RoleUser, Content: backend.TextContent("is my selected text alright?")}})
	for event := range turn.Events() {
		switch event.Kind {
		case agent.EventApproval:
			asked = append(asked, event.Call.Input)
			turn.Decide(event.Call.ID, allow)
		case agent.EventToolEnd:
			ends = append(ends, event)
		}
	}
	return asked, ends
}

func TestReadingTheSelectionAsksNamingTheAppThenMarksTheTurnPrivate(t *testing.T) {
	sel := &recordingSelection{source: editorSource, known: true, text: "this are fine"}
	r := newSelectionRig(t, sel)
	asked, ends := r.turnEvents(true, callTurn("c1", "read_selection", map[string]any{}))
	if len(asked) != 1 || !strings.HasPrefix(asked[0], "Read the text selected in Editor?") {
		t.Fatalf("asked %q; want one question naming Editor", asked)
	}
	if !strings.Contains(asked[0], "checks its window, not the text field") {
		t.Fatalf("the question %q does not say the text field cannot be checked", asked[0])
	}
	if len(ends) != 1 || !ends[0].Private || !strings.Contains(ends[0].Result, "this are fine") {
		t.Fatalf("ends = %+v; want one private result holding the selection", ends)
	}
}

func TestARefusedReadReadsNothing(t *testing.T) {
	sel := &recordingSelection{source: editorSource, known: true, text: "secret"}
	r := newSelectionRig(t, sel)
	_, ends := r.turnEvents(false, callTurn("c1", "read_selection", map[string]any{}))
	if sel.reads != 0 {
		t.Fatalf("a refused read read the selection %d times", sel.reads)
	}
	if len(ends) != 1 || strings.Contains(ends[0].Result, "secret") {
		t.Fatalf("ends = %+v", ends)
	}
}

func TestWithoutARecordedSourceTheReadFailsBeforeAsking(t *testing.T) {
	for name, sel := range map[string]Selection{"unknown source": &recordingSelection{}, "unsupported computer": nil} {
		t.Run(name, func(t *testing.T) {
			r := newSelectionRig(t, sel)
			asked, ends := r.turnEvents(true, callTurn("c1", "read_selection", map[string]any{}))
			if len(asked) != 0 || len(ends) != 1 || ends[0].Status != agent.CallFailed {
				t.Fatalf("asked %q, ends %+v; want a failure before any question", asked, ends)
			}
		})
	}
}

func TestReplacingAsksWithTheWholeTextAndWritesThatText(t *testing.T) {
	sel := &recordingSelection{source: editorSource, known: true, text: "this are fine"}
	sel.source.Control = "field-1"
	r := newSelectionRig(t, sel)
	long := strings.Repeat("This is fine. ", 40)
	asked, ends := r.turnEvents(true, callTurn("c1", "replace_selection", map[string]any{"text": long}))
	if len(asked) != 1 || !strings.HasPrefix(asked[0], "Replace the text selected in Editor with:\n") || !strings.HasSuffix(asked[0], long) {
		t.Fatalf("asked %q; want the whole new text", asked)
	}
	if strings.Contains(asked[0], "checks") {
		t.Fatalf("a known text field still says what Nevermind cannot check: %q", asked[0])
	}
	if len(sel.replaced) != 1 || sel.replaced[0] != long || ends[0].Status != agent.CallRan {
		t.Fatalf("replaced %q, ends %+v", sel.replaced, ends)
	}
}

func TestARefusedOrFailedReplacementLeavesTheSelection(t *testing.T) {
	sel := &recordingSelection{source: editorSource, known: true}
	r := newSelectionRig(t, sel)
	r.turnEvents(false, callTurn("c1", "replace_selection", map[string]any{"text": "new"}))
	if len(sel.replaced) != 0 {
		t.Fatalf("a refused replacement wrote %q", sel.replaced)
	}
	sel.replaceOK = selection.ErrSelectionChanged
	_, ends := r.turnEvents(true, callTurn("c2", "replace_selection", map[string]any{"text": "new"}))
	if len(ends) != 1 || !strings.Contains(ends[0].Result, selection.ErrSelectionChanged.Error()) {
		t.Fatalf("ends = %+v; want the changed-selection message", ends)
	}
}

func TestAReplacementQuestionShowsTheTextFirstAndThenWhatCannotBeChecked(t *testing.T) {
	r := newSelectionRig(t, &recordingSelection{source: editorSource, known: true})
	asked, _ := r.turnEvents(false, callTurn("c1", "replace_selection", map[string]any{"text": "This is fine."}))
	want := "Replace the text selected in Editor with:\nThis is fine.\nNevermind checks its window, not the text field."
	if len(asked) != 1 || asked[0] != want {
		t.Fatalf("asked %q; want %q", asked, want)
	}
}
