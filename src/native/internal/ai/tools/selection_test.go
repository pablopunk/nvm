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

var (
	editorApp    = platform.WindowApp{PID: 7, BundleID: "editor", Name: "Editor"}
	editorWindow = platform.FocusTarget{Window: "0x700", PID: 7}
)

// paletteAway stands in for the palette's handoff: it counts the reads it let run.
type paletteAway struct{ reads int }

func (p *paletteAway) WhileAway(_ context.Context, _ selection.Summon, read func() error) error {
	p.reads++
	return read()
}

// selectionWorld is a palette summon over an editor whose selected text the fake copy gesture puts on the clipboard.
type selectionWorld struct {
	set     *fake.Set
	away    *paletteAway
	summons *selection.Summons
}

func summonsOver(text string) selectionWorld {
	set := fake.NewSet()
	set.SelectedText.Select(text)
	engine := selection.New(selection.Deps{Clock: set.Clock, Clipboard: set.Clipboard, SelectedText: set.SelectedText,
		Focus: set.Focus, Source: func() platform.FocusTarget { return editorWindow }})
	away := &paletteAway{}
	summons := selection.NewSummons(engine, away, func(_ context.Context, summon selection.Summon) selection.Summon {
		summon.Window, summon.WindowTitle = "7:700", "Draft.txt"
		return summon
	})
	summons.Begin(editorApp, editorWindow)
	return selectionWorld{set: set, away: away, summons: summons}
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
	world := summonsOver("this are fine")
	r := newSelectionRig(t, world.summons)
	asked, ends := r.turnEvents(answer(true), readCall())
	if want := "Read the text selected in Editor, window “Draft.txt”?"; len(asked) != 1 || asked[0] != want {
		t.Fatalf("asked %q; want %q", asked, want)
	}
	if len(ends) != 1 || !ends[0].Private || !strings.Contains(ends[0].Result, "this are fine") {
		t.Fatalf("ends = %+v; want one private result holding the selection", ends)
	}
	if world.away.reads != 1 {
		t.Fatalf("the palette gave the keyboard away %d times; want once", world.away.reads)
	}
}

func TestNothingIsReadBeforeTheUserAllows(t *testing.T) {
	world := summonsOver("secret")
	r := newSelectionRig(t, world.summons)
	_, ends := r.turnEvents(func() bool {
		if world.away.reads != 0 || len(world.set.SelectedText.Requests()) != 0 {
			t.Errorf("the selection was read before the answer")
		}
		return false
	}, readCall())
	if world.away.reads != 0 || len(world.set.SelectedText.Requests()) != 0 || world.set.SelectedText.AccessibleReads() != 0 {
		t.Fatal("a refused read read the selection")
	}
	if len(ends) != 1 || strings.Contains(ends[0].Result, "secret") {
		t.Fatalf("ends = %+v", ends)
	}
}

func TestAnApprovalForOneSummonIsRefusedAfterTheNext(t *testing.T) {
	world := summonsOver("from summon A")
	r := newSelectionRig(t, world.summons)
	_, ends := r.turnEvents(func() bool {
		world.summons.Begin(platform.WindowApp{PID: 9, Name: "Terminal"}, platform.FocusTarget{Window: "0x900", PID: 9})
		return true
	}, readCall())
	if len(ends) != 1 || ends[0].Status != agent.CallFailed || !strings.Contains(ends[0].Result, selection.ErrSummonChanged.Error()) {
		t.Fatalf("ends = %+v; want the summon-changed refusal", ends)
	}
	if world.away.reads != 0 || len(world.set.SelectedText.Requests()) != 0 {
		t.Fatal("a read for an earlier summon reached an app")
	}
}

func TestAProtectedFieldIsRefusedAfterTheApproval(t *testing.T) {
	world := summonsOver("hunter2")
	world.set.SelectedText.Protect(true)
	r := newSelectionRig(t, world.summons)
	asked, ends := r.turnEvents(answer(true), readCall())
	if len(asked) != 1 || len(ends) != 1 || ends[0].Status != agent.CallFailed || strings.Contains(ends[0].Result, "hunter2") {
		t.Fatalf("asked %q, ends %+v; want a refusal that holds no text", asked, ends)
	}
	if !strings.Contains(ends[0].Result, selection.ErrProtectedField.Error()) || len(world.set.SelectedText.Requests()) != 0 {
		t.Fatalf("result %q; copies %v", ends[0].Result, world.set.SelectedText.Requests())
	}
}

func TestNoRecordedAppFailsBeforeAsking(t *testing.T) {
	world := summonsOver("words")
	world.summons.End()
	r := newSelectionRig(t, world.summons)
	asked, ends := r.turnEvents(answer(true), readCall())
	if len(asked) != 0 || len(ends) != 1 || ends[0].Status != agent.CallFailed {
		t.Fatalf("asked %q, ends %+v; want a failure before any question", asked, ends)
	}
	if !strings.Contains(ends[0].Result, selection.ErrNoRecordedSource.Error()) {
		t.Fatalf("result %q does not say no app was recorded", ends[0].Result)
	}
}

func TestReadSelectionIsOfferedOnlyWhereTheSelectionCanBeRead(t *testing.T) {
	world := summonsOver("")
	for name, sel := range map[string]Selection{"supported": world.summons, "unsupported": nil} {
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

// The question names a window, whose title is private: what is kept of the call holds a stub.
func TestTheSelectionQuestionIsPrivateInput(t *testing.T) {
	world := summonsOver("words")
	prepared, err := selectionTools{selection: world.summons}.prepareRead(context.Background(), nil)
	if err != nil || !prepared.PrivateInput {
		t.Fatalf("prepared = %+v, %v; want a private input", prepared, err)
	}
}

// A summon whose window lookup never answers fails the call with a tool error, unasked and unread, the lookup itself is
// cancelled, and the turn ends.
func TestABlockedSelectionNamingTimesOutAndTheTurnEnds(t *testing.T) {
	away := &paletteAway{}
	namingReturned := make(chan struct{})
	summons := selection.NewSummons(nil, away, func(ctx context.Context, summon selection.Summon) selection.Summon {
		defer close(namingReturned)
		<-ctx.Done()
		return summon
	})
	summons.Begin(editorApp, editorWindow)
	r := newSelectionRig(t, summons)
	clock := fake.NewClock()
	model := agent.NewScriptedModel(readCall(), agent.ScriptedTurn{Chunks: []agent.ModelChunk{{Text: "Okay."}}})
	setup := agent.Setup{Model: model, Tools: r.set.Tools, Policy: r.set.Policy, Clock: clock}
	turn := agent.Start(context.Background(), setup, []backend.Message{{Role: backend.RoleUser, Content: backend.TextContent("what does my selected text say")}})
	collected := make(chan []agent.Event, 1)
	go func() {
		var events []agent.Event
		for event := range turn.Events() {
			events = append(events, event)
		}
		collected <- events
	}()
	clock.AwaitTimerDueIn(agent.PrepareTimeout)
	clock.Advance(agent.PrepareTimeout)
	events := <-collected
	var asked int
	var ends []agent.Event
	for _, event := range events {
		switch event.Kind {
		case agent.EventApproval:
			asked++
		case agent.EventToolEnd:
			ends = append(ends, event)
		}
	}
	last := events[len(events)-1]
	if asked != 0 || away.reads != 0 || len(ends) != 1 || ends[0].Status != agent.CallFailed {
		t.Fatalf("asked %d, read %d, ends %+v; want one failure, unasked and unread", asked, away.reads, ends)
	}
	if last.Kind != agent.EventDone {
		t.Fatalf("the turn ended with %+v; want done", last)
	}
	select {
	case <-namingReturned:
	default:
		t.Fatal("the window lookup still runs after its call failed")
	}
}
