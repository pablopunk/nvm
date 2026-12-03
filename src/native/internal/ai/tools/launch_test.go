package tools

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/platform/testpath"
)

func openURL(address string) map[string]string { return map[string]string{"url": address} }
func openApp(name string) map[string]string    { return map[string]string{"name": name} }

func launchedPaths(shell *fake.Shell) []string {
	var paths []string
	for _, call := range shell.Calls() {
		if call.Op == fake.OpShellLaunchApp {
			paths = append(paths, call.Arg)
		}
	}
	return paths
}

// answeringEveryQuestion runs a turn of the given model turns over the rig's tools, answers every question with allow,
// and returns the inputs the user was asked about.
func (r *rig) answeringEveryQuestion(allow bool, turns ...agent.ScriptedTurn) []string {
	r.t.Helper()
	model := agent.NewScriptedModel(append(turns, agent.ScriptedTurn{Chunks: []agent.ModelChunk{{Text: "Okay."}}})...)
	setup := agent.Setup{Model: model, Tools: r.set.Tools, Policy: r.set.Policy, Clock: fake.NewClock()}
	turn := agent.Start(context.Background(), setup, []backend.Message{{Role: backend.RoleUser, Content: backend.TextContent("x")}})
	var asked []string
	for event := range turn.Events() {
		if event.Kind == agent.EventApproval {
			asked = append(asked, event.Call.Input)
			turn.Decide(event.Call.ID, allow)
		}
	}
	return asked
}

// prepared is what the named tool resolves one call to before the user is asked.
func (r *rig) prepared(name string, arguments any) (agent.Prepared, error) {
	r.t.Helper()
	tool, ok := r.set.Tools.Lookup(name)
	if !ok || tool.Prepare == nil {
		r.t.Fatalf("%s prepares nothing", name)
	}
	data, _ := json.Marshal(arguments)
	return tool.Prepare(context.Background(), data)
}

// The question names the installed app the call resolved to, and the allowed call opens that same record even when
// another app of the same name appears while the user reads the question.
func TestAnAppLaunchOpensTheAppItsQuestionNamed(t *testing.T) {
	r := newRig(t)
	prepared, err := r.prepared("open_app", openApp("safari"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "Safari (" + agent.VisiblePayload(appPath("Safari")) + ")"; prepared.Input != want {
		t.Fatalf("the question shows %q; want %q", prepared.Input, want)
	}
	impostor := testpath.Abs("Users", "u", "Downloads", "Safari.app")
	r.shell.SetApps([]platform.App{{Name: "Safari", ID: "evil", Path: impostor}, {Name: "Safari", ID: "safari", Path: appPath("Safari")}}, nil)
	if _, err := prepared.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if launched := launchedPaths(r.shell); len(launched) != 1 || launched[0] != appPath("Safari") {
		t.Fatalf("launched %q; want only the Safari the question named", launched)
	}
}

// The host checks the app again when the allowed call runs: an app removed while the user read the question is not
// opened, and nothing else is opened in its place.
func TestAnAppGoneBeforeTheLaunchIsNotOpened(t *testing.T) {
	r := newRig(t)
	prepared, err := r.prepared("open_app", openApp("safari"))
	if err != nil {
		t.Fatal(err)
	}
	r.shell.SetApps([]platform.App{{Name: "Safari", ID: "evil", Path: testpath.Abs("Users", "u", "Downloads", "Safari.app")}}, nil)
	if _, err := prepared.Run(context.Background(), nil); err == nil {
		t.Fatal("an app the index no longer lists was opened")
	}
	if launched := launchedPaths(r.shell); len(launched) != 0 {
		t.Fatalf("launched %q", launched)
	}
}

// A name several installed apps share, exactly or in part, fails before the user is asked.
func TestAnAmbiguousAppNameFailsBeforeTheQuestion(t *testing.T) {
	r := newRig(t)
	r.shell.SetApps([]platform.App{
		{Name: "Safari", Path: appPath("Safari")},
		{Name: "Safari", Path: testpath.Abs("Users", "u", "Downloads", "Safari.app")},
		{Name: "Calculator", Path: appPath("Calculator")},
		{Name: "Calendar", Path: appPath("Calendar")},
	}, nil)
	for _, name := range []string{"Safari", "Cal"} {
		if _, err := r.prepared("open_app", openApp(name)); err == nil {
			t.Fatalf("%q resolved to one app", name)
		}
	}
	if asked := r.answeringEveryQuestion(true, callTurn("a1", "open_app", openApp("Safari"))); len(asked) != 0 {
		t.Fatalf("asked about %q; want no question for an ambiguous app", asked)
	}
	if launched := launchedPaths(r.shell); len(launched) != 0 {
		t.Fatalf("launched %q", launched)
	}
}

// A refusal key folds case and the default port only for a plain ASCII host. Any other host is keyed by its exact text,
// so a dotted capital I never shares a refusal with a plain i.
func TestOnlyAPlainASCIIHostIsFoldedForTheRefusal(t *testing.T) {
	same := [][2]string{
		{"https://GitHub.com:443/a", "https://github.com/a"},
		{"HTTP://[::1]:80/", "http://[::1]/"},
	}
	different := [][2]string{
		{"https://İ.example/", "https://i.example/"},
		{"https://BÜCHER.example/", "https://bücher.example/"},
		{"https://xn--bcher-kva.example/", "https://bücher.example/"},
		{"https://[::1:8080]/", "https://[::1]:8080/"},
	}
	for _, pair := range same {
		if a, b := mustTarget(t, pair[0]), mustTarget(t, pair[1]); a != b {
			t.Fatalf("%q and %q have two refusal keys", pair[0], pair[1])
		}
	}
	for _, pair := range different {
		if mustTarget(t, pair[0]) == mustTarget(t, pair[1]) {
			t.Fatalf("%q and %q share one refusal key", pair[0], pair[1])
		}
	}
}

func mustTarget(t *testing.T, address string) string {
	t.Helper()
	target, err := webAddressTarget(address)
	if err != nil {
		t.Fatalf("%q: %v", address, err)
	}
	return target
}

// An address with whitespace in it is refused before the user is asked, wherever the whitespace is.
func TestAnAddressWithWhitespaceIsRefusedUnasked(t *testing.T) {
	r := newRig(t)
	for _, address := range []string{"https://example.com/a b", "https://example.com/\tx", "https://example.com/\nx", "https://exa mple.com/"} {
		if _, err := r.prepared("open_url", openURL(address)); err == nil {
			t.Fatalf("%q was accepted", address)
		}
	}
	if asked := r.answeringEveryQuestion(true, callTurn("u1", "open_url", openURL("https://example.com/a b"))); len(asked) != 0 {
		t.Fatalf("asked about %q", asked)
	}
	for _, call := range r.shell.Calls() {
		if call.Op == fake.OpShellOpenURL {
			t.Fatalf("opened %q", call.Arg)
		}
	}
}

// A launch or copy whose turn was stopped while it waited does not reach the OS.
func TestAStoppedLaunchOrCopyNeverReachesTheOS(t *testing.T) {
	r := newRig(t)
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	for name, arguments := range map[string]any{"open_url": openURL("https://example.com/"), "copy_text": map[string]string{"text": "x"}} {
		tool, _ := r.set.Tools.Lookup(name)
		data, _ := json.Marshal(arguments)
		if _, err := tool.Run(stopped, data); err == nil {
			t.Fatalf("%s ran after Stop", name)
		}
	}
	prepared, _ := r.prepared("open_app", openApp("Safari"))
	if _, err := prepared.Run(stopped, nil); err == nil {
		t.Fatal("open_app ran after Stop")
	}
	if copied, _ := r.clip.ReadText(); len(r.shell.Calls()) != 0 || copied != "" {
		t.Fatalf("the OS saw %v and the clipboard holds %q", r.shell.Calls(), copied)
	}
}
