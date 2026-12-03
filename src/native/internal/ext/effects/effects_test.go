package effects

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

var notes = Target{Key: "app|com.example.notes|/Applications/Notes.app", Label: "Notes (/Applications/Notes.app)"}

func userRun() context.Context {
	return WithPresence(protocol.WithRequestMethod(context.Background(), protocol.MethodRun), PresenceUser)
}

func backgroundRun() context.Context {
	return WithPresence(protocol.WithRequestMethod(context.Background(), protocol.MethodRun), PresenceBackground)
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

func TestPresenceFailsClosed(t *testing.T) {
	cases := map[string]struct {
		ctx  context.Context
		want Presence
	}{
		"no method":                  {context.Background(), PresenceBackground},
		"a run without presence":     {protocol.WithRequestMethod(context.Background(), protocol.MethodRun), PresenceBackground},
		"a user run":                 {userRun(), PresenceUser},
		"a background run":           {backgroundRun(), PresenceBackground},
		"a search marked user":       {WithPresence(protocol.WithRequestMethod(context.Background(), protocol.MethodSearch), PresenceUser), PresenceBackground},
		"a chat tool call":           {protocol.WithRequestMethod(context.Background(), protocol.MethodAITool), PresenceUser},
		"a tool call under a job":    {protocol.WithRequestMethod(backgroundRun(), protocol.MethodAITool), PresenceBackground},
		"a job re-marked as present": {WithPresence(backgroundRun(), PresenceUser), PresenceBackground},
	}
	for name, tc := range cases {
		if got := PresenceOf(tc.ctx); got != tc.want {
			t.Errorf("%s: presence = %v, want %v", name, got, tc.want)
		}
	}
}

func TestPresenceOfLaunchTellsJobsFromTheUser(t *testing.T) {
	interval := api.Trigger{Type: api.TriggerInterval}
	cases := map[string]struct {
		launch api.LaunchContext
		want   Presence
	}{
		"palette":           {api.LaunchContext{}, PresenceUser},
		"shortcut":          {api.LaunchContext{Reason: "manual"}, PresenceUser},
		"job run by hand":   {api.LaunchContext{Reason: "manual", Trigger: &interval}, PresenceUser},
		"startup":           {api.LaunchContext{Reason: "startup"}, PresenceBackground},
		"interval":          {api.LaunchContext{Reason: "interval", Trigger: &interval}, PresenceBackground},
		"scheduled once":    {api.LaunchContext{Reason: "once"}, PresenceBackground},
		"file event":        {api.LaunchContext{Reason: "event:files.changed"}, PresenceBackground},
		"unknown triggered": {api.LaunchContext{Reason: "later", Trigger: &interval}, PresenceBackground},
	}
	for name, tc := range cases {
		if got := PresenceOfLaunch(tc.launch); got != tc.want {
			t.Errorf("%s: presence = %v, want %v", name, got, tc.want)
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
	want := Question{Action: "Force quit Notes (/Applications/Notes.app)", Detail: "Unsaved changes in it may be lost."}
	if len(asked) != 1 || asked[0] != want {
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
