package effects

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

var notes = Target{Key: "app|com.example.notes|/Applications/Notes.app", Label: "Notes (/Applications/Notes.app)"}

func userRun() context.Context {
	return WithUserPresence(protocol.WithRequestMethod(context.Background(), protocol.MethodRun))
}

func backgroundRun() context.Context {
	return WithBackground(protocol.WithRequestMethod(context.Background(), protocol.MethodRun))
}

func resolvingTo(target Target) func() (Target, error) {
	return func() (Target, error) { return target, nil }
}

// recordingAsk answers every question with answer and records it.
func recordingAsk(answer error, asked *[]Question) Ask {
	return func(_ context.Context, question Question) error {
		*asked = append(*asked, question)
		return answer
	}
}

func TestAnOpWithoutARuleAsksAndNeverRunsInTheBackground(t *testing.T) {
	rule := RuleFor("input.type")
	if rule.Consent != ConsentAskEveryTime || rule.RunsInBackground {
		t.Fatalf("rule of an unknown op = %+v; want it to ask and refuse background runs", rule)
	}
}

func TestPresenceIsBackgroundUnlessAnEntryPointMarkedTheUser(t *testing.T) {
	run := protocol.WithRequestMethod(context.Background(), protocol.MethodRun)
	cases := map[string]struct {
		ctx  context.Context
		want Presence
	}{
		"no method":                     {context.Background(), PresenceBackground},
		"an unmarked run":               {run, PresenceBackground},
		"an unmarked chat tool call":    {protocol.WithRequestMethod(context.Background(), protocol.MethodAITool), PresenceBackground},
		"a run the user started":        {userRun(), PresenceUser},
		"a background run":              {backgroundRun(), PresenceBackground},
		"a search marked as the user's": {WithUserPresence(protocol.WithRequestMethod(context.Background(), protocol.MethodSearch)), PresenceBackground},
		"a tool call under a user run":  {protocol.WithRequestMethod(userRun(), protocol.MethodAITool), PresenceUser},
		"a tool call under a job":       {protocol.WithRequestMethod(backgroundRun(), protocol.MethodAITool), PresenceBackground},
		"a job marked as the user's":    {WithUserPresence(backgroundRun()), PresenceBackground},
		"a user run a job then ran":     {WithBackground(userRun()), PresenceBackground},
	}
	for name, tc := range cases {
		if got := PresenceOf(tc.ctx); got != tc.want {
			t.Errorf("%s: presence = %v, want %v", name, got, tc.want)
		}
	}
}

func TestLaunchContextTellsBackgroundRuns(t *testing.T) {
	interval := api.Trigger{Type: api.TriggerInterval}
	cases := map[string]struct {
		launch api.LaunchContext
		want   bool
	}{
		"palette":        {api.LaunchContext{}, false},
		"shortcut":       {api.LaunchContext{Reason: "manual"}, false},
		"triggered":      {api.LaunchContext{Reason: "manual", Trigger: &interval}, true},
		"startup":        {api.LaunchContext{Reason: "startup"}, true},
		"interval":       {api.LaunchContext{Reason: "interval"}, true},
		"scheduled once": {api.LaunchContext{Reason: "once"}, true},
		"file event":     {api.LaunchContext{Reason: "event:files.changed"}, true},
		"view refresh":   {api.LaunchContext{Reason: "refresh", Refresh: true}, true},
		"bare refresh":   {api.LaunchContext{Refresh: true}, true},
		"refresh reason": {api.LaunchContext{Reason: "refresh"}, true},
	}
	for name, tc := range cases {
		if got := LaunchIsBackground(tc.launch); got != tc.want {
			t.Errorf("%s: background = %v, want %v", name, got, tc.want)
		}
	}
}

func TestABackgroundRunOfAnAskingEffectIsRefusedWithoutAQuestion(t *testing.T) {
	var asked []Question
	err := Admit(backgroundRun(), Request{Op: OpForceQuitApp, Target: notes, Resolve: resolvingTo(notes)}, recordingAsk(nil, &asked))
	var refusal Refusal
	if !errors.As(err, &refusal) || !errors.Is(err, api.ErrPermission) || !strings.Contains(refusal.Message, "does not run in the background") {
		t.Fatalf("background force quit = %v; want a permission refusal", err)
	}
	if len(asked) != 0 {
		t.Fatalf("a background run asked %+v", asked)
	}
}

func TestAQuietEffectRunsInTheBackgroundWithoutAQuestion(t *testing.T) {
	var asked []Question
	if err := Admit(backgroundRun(), Request{Op: OpQuitApp, Target: notes}, recordingAsk(nil, &asked)); err != nil || len(asked) != 0 {
		t.Fatalf("background quit = %v, asked %+v; want it to run unasked", err, asked)
	}
}

func TestTheQuestionNamesTheExactEffectAndTarget(t *testing.T) {
	var asked []Question
	if err := Admit(userRun(), Request{Op: OpForceQuitApp, Target: notes, Resolve: resolvingTo(notes)}, recordingAsk(nil, &asked)); err != nil {
		t.Fatalf("allowed force quit = %v", err)
	}
	want := Question{Action: "Force quit Notes (/Applications/Notes.app)", Detail: "Unsaved changes in it may be lost.", Target: notes.Key}
	if len(asked) != 1 || !reflect.DeepEqual(asked[0], want) {
		t.Fatalf("asked %+v; want %+v", asked, want)
	}
}

func TestADeclineRefusesTheEffect(t *testing.T) {
	declined := errors.New("cancelled")
	var asked []Question
	if err := Admit(userRun(), Request{Op: OpQuitAllApps, Target: EveryRunningApp, Resolve: resolvingTo(EveryRunningApp)}, recordingAsk(declined, &asked)); !errors.Is(err, declined) {
		t.Fatalf("declined quit all = %v; want the decline", err)
	}
}

func TestAnAnswerDoesNotCoverATargetThatChanged(t *testing.T) {
	other := Target{Key: "app|com.example.other|/Applications/Notes.app", Label: "Notes (/Applications/Notes.app)"}
	var asked []Question
	err := Admit(userRun(), Request{Op: OpForceQuitApp, Target: notes, Resolve: resolvingTo(other)}, recordingAsk(nil, &asked))
	if !errors.Is(err, api.ErrPermission) || !strings.Contains(err.Error(), "changed after you were asked") {
		t.Fatalf("force quit of a swapped app = %v; want a refusal", err)
	}
}

func TestAnAskingEffectIsRefusedWithoutAQuestionPortOrATargetCheck(t *testing.T) {
	if err := Admit(userRun(), Request{Op: OpForceQuitApp, Target: notes, Resolve: resolvingTo(notes)}, nil); !errors.Is(err, api.ErrPermission) {
		t.Fatalf("force quit without a question port = %v; want a refusal", err)
	}
	var asked []Question
	if err := Admit(userRun(), Request{Op: OpForceQuitApp, Target: notes}, recordingAsk(nil, &asked)); !errors.Is(err, api.ErrPermission) {
		t.Fatalf("force quit without a target check = %v; want a refusal", err)
	}
}

func TestAFailedTargetCheckRefusesTheEffect(t *testing.T) {
	gone := errors.New("the index does not list it")
	var asked []Question
	resolve := func() (Target, error) { return Target{}, gone }
	if err := Admit(userRun(), Request{Op: OpForceQuitApp, Target: notes, Resolve: resolve}, recordingAsk(nil, &asked)); !errors.Is(err, gone) {
		t.Fatalf("force quit of an app that left the index = %v; want the lookup failure", err)
	}
}
