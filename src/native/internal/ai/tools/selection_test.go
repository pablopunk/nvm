package tools

import (
	"context"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/features/selection"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

var editorSource = platform.SelectionSource{AppName: "Editor", AppID: "editor", PID: 7, LaunchedAt: "1", WindowTitle: "Draft.txt"}

// summonsOver is a palette summon over a fake field holding text.
func summonsOver(text string) (*selection.Summons, *fake.SelectionSources) {
	sources := fake.NewSelectionSources()
	sources.Focus(editorSource, text)
	summons := selection.NewSummons(sources)
	summons.Begin(fake.FrontApp(editorSource))
	return summons, sources
}

func newSelectionRig(t *testing.T, sel Selection) *rig {
	t.Helper()
	r := newRig(t)
	deps := Deps{Home: home, FS: r.fs, Shell: r.shell, Clipboard: r.clip, Canonicalize: func(path string) (string, error) { return path, nil }}
	if sel != nil {
		deps.Selection = sel
	}
	set, err := Standard(deps)
	if err != nil {
		t.Fatal(err)
	}
	r.set = set
	return r
}

// turnEvents runs the model turns and returns the questions and the tool ends. decide answers each question; it may
// change the world first, as the user summoning the palette again before answering does.
func (r *rig) turnEvents(decide func() bool, turns ...agent.ScriptedTurn) (asked []string, ends []agent.Event) {
	r.t.Helper()
	model := agent.NewScriptedModel(append(turns, agent.ScriptedTurn{Chunks: []agent.ModelChunk{{Text: "Okay."}}})...)
	setup := agent.Setup{Model: model, Tools: r.set.Tools, Policy: r.set.Policy, Clock: fake.NewClock()}
	turn := agent.Start(context.Background(), setup, []backend.Message{{Role: backend.RoleUser, Content: backend.TextContent("is my selected text alright?")}})
	for event := range turn.Events() {
		switch event.Kind {
		case agent.EventApproval:
			asked = append(asked, event.Call.Input)
			turn.Decide(event.Call.ID, decide())
		case agent.EventToolEnd:
			ends = append(ends, event)
		}
	}
	return asked, ends
}

func answer(allow bool) func() bool { return func() bool { return allow } }

func readCall() agent.ScriptedTurn { return callTurn("c1", ReadSelectionToolName, map[string]any{}) }

func TestReadingTheSelectionAsksNamingTheAppAndWindowThenMarksTheTurnPrivate(t *testing.T) {
	summons, _ := summonsOver("this are fine")
	r := newSelectionRig(t, summons)
	asked, ends := r.turnEvents(answer(true), readCall())
	if want := "Read the text selected in Editor, window “Draft.txt”?"; len(asked) != 1 || asked[0] != want {
		t.Fatalf("asked %q; want %q", asked, want)
	}
	if len(ends) != 1 || !ends[0].Private || !strings.Contains(ends[0].Result, "this are fine") {
		t.Fatalf("ends = %+v; want one private result holding the selection", ends)
	}
}

func TestNothingIsReadBeforeTheUserAllows(t *testing.T) {
	summons, sources := summonsOver("secret")
	r := newSelectionRig(t, summons)
	_, ends := r.turnEvents(func() bool {
		if reads := sources.Holds()[0].Reads(); reads != 0 {
			t.Errorf("the selection was read %d times before the answer", reads)
		}
		return false
	}, readCall())
	if reads := sources.Holds()[0].Reads(); reads != 0 {
		t.Fatalf("a refused read read the selection %d times", reads)
	}
	if len(ends) != 1 || strings.Contains(ends[0].Result, "secret") {
		t.Fatalf("ends = %+v", ends)
	}
}

func TestAnApprovalForOneSummonIsRefusedAfterTheNext(t *testing.T) {
	summons, sources := summonsOver("from summon A")
	r := newSelectionRig(t, summons)
	_, ends := r.turnEvents(func() bool {
		terminal := platform.SelectionSource{AppName: "Terminal", AppID: "terminal", PID: 9, LaunchedAt: "2"}
		sources.Focus(terminal, "from summon B")
		summons.Begin(fake.FrontApp(terminal))
		return true
	}, readCall())
	if len(ends) != 1 || ends[0].Status != agent.CallFailed || !strings.Contains(ends[0].Result, selection.ErrSummonChanged.Error()) {
		t.Fatalf("ends = %+v; want the summon-changed refusal", ends)
	}
	for i, hold := range sources.Holds() {
		if hold.Reads() != 0 {
			t.Fatalf("hold %d was read", i)
		}
	}
}

func TestAProtectedFieldIsRefusedAfterTheApproval(t *testing.T) {
	sources := fake.NewSelectionSources()
	sources.Focus(editorSource, "hunter2").Protect()
	summons := selection.NewSummons(sources)
	summons.Begin(fake.FrontApp(editorSource))
	r := newSelectionRig(t, summons)
	asked, ends := r.turnEvents(answer(true), readCall())
	if len(asked) != 1 || len(ends) != 1 || ends[0].Status != agent.CallFailed || strings.Contains(ends[0].Result, "hunter2") {
		t.Fatalf("asked %q, ends %+v; want a refusal that holds no text", asked, ends)
	}
}

func TestAFailedCaptureFailsBeforeAsking(t *testing.T) {
	sources := fake.NewSelectionSources()
	sources.Fail(platform.ErrNotFound)
	summons := selection.NewSummons(sources)
	summons.Begin(fake.FrontApp(editorSource))
	r := newSelectionRig(t, summons)
	asked, ends := r.turnEvents(answer(true), readCall())
	if len(asked) != 0 || len(ends) != 1 || ends[0].Status != agent.CallFailed {
		t.Fatalf("asked %q, ends %+v; want a failure before any question", asked, ends)
	}
	if !strings.Contains(ends[0].Result, selection.ErrNoRecordedSource.Error()) {
		t.Fatalf("result %q does not say no field was recorded", ends[0].Result)
	}
}

func TestReadSelectionIsOfferedOnlyWhereTheSelectionCanBeRead(t *testing.T) {
	summons, _ := summonsOver("")
	for name, sel := range map[string]Selection{"supported": summons, "unsupported": nil} {
		r := newSelectionRig(t, sel)
		tool, offered := r.set.Tools.Lookup(ReadSelectionToolName)
		if offered != (sel != nil) {
			t.Fatalf("%s: read_selection offered = %v", name, offered)
		}
		if offered && (!tool.Confirm || !tool.ReadsPrivateData) {
			t.Fatalf("read_selection must ask every time and read private data: %+v", tool)
		}
	}
}
