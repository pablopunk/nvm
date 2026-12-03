package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/supervisor"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/shortcuts"
	"github.com/pablopunk/nvm/native/internal/shortcuts/actioncli"
)

func (c cliInstance) runCLICommandWith(t *testing.T, actionID string, args actioncli.Arguments) actioncli.Response {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return c.app.runActionCommand(ctx, actionID, args)
}

func (c cliInstance) awaitNotification(t *testing.T, body string) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		for _, shown := range c.notifier.Shown() {
			if shown.Body == body {
				return
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("no notification %q; got %v", body, c.notifier.Shown())
}

// Arguments cross into the extension's child process and reach the handler through its launch context, checked and in
// canonical form.
func TestRunPassesDeclaredArgumentsToAFolderExtension(t *testing.T) {
	dir := t.TempDir()
	installCLIFixture(t, dir)
	second := startCLIInstance(t, dir)
	r := second.runCLICommandWith(t, "extension:"+cliFixture+":greet", actioncli.Arguments{"name": "Ada Lovelace", "times": "2.50", "loud": "YES"})
	if r.Outcome != actioncli.Started {
		t.Fatalf("run: %+v", r)
	}
	second.awaitNotification(t, "greeted Ada Lovelace x2.5 loud=true via command-line")
}

// The receiving instance refuses what the command does not declare, before the extension runs.
func TestRunRefusesArgumentsTheCommandDoesNotAccept(t *testing.T) {
	dir := t.TempDir()
	installCLIFixture(t, dir)
	second := startCLIInstance(t, dir)
	greet := "extension:" + cliFixture + ":greet"
	for _, tc := range []struct {
		actionID string
		args     actioncli.Arguments
		want     string
	}{
		{"extension:" + cliFixture + ":ping", actioncli.Arguments{"name": "x"}, "takes no arguments"},
		{greet, actioncli.Arguments{"name": "x", "colour": "red"}, `no argument "colour"`},
		{greet, actioncli.Arguments{"times": "2"}, `"name" is required`},
		{greet, actioncli.Arguments{"name": "x", "times": "two"}, "must be a number"},
		{greet, actioncli.Arguments{"name": "x", "loud": "maybe"}, "true or false"},
		{greet, actioncli.Arguments{"name": strings.Repeat("x", 4097)}, "longer than"},
	} {
		r := second.runCLICommandWith(t, tc.actionID, tc.args)
		if r.Outcome != actioncli.Rejected || !strings.Contains(r.Message, tc.want) || !strings.Contains(r.Message, "nothing ran") {
			t.Errorf("%s %.40v: %+v, want a refusal with %q", tc.actionID, tc.args, r, tc.want)
		}
	}
	if shown := second.notifier.Shown(); len(shown) != 0 {
		t.Fatalf("a refused run reached the extension: %v", shown)
	}
}

// A run without arguments stays the command's plain run, even when it declares required arguments.
func TestRunWithoutArgumentsKeepsThePlainRun(t *testing.T) {
	dir := t.TempDir()
	installCLIFixture(t, dir)
	second := startCLIInstance(t, dir)
	if r := second.runCLICommand(t, "extension:"+cliFixture+":greet"); r.Outcome != actioncli.Started {
		t.Fatalf("run: %+v", r)
	}
	second.awaitNotification(t, "greeted  x0 loud=false via manual")
}

// A disabled extension is refused with or without arguments.
func TestRunRefusesArgumentsForATurnedOffExtension(t *testing.T) {
	dir := t.TempDir()
	installCLIFixture(t, dir)
	second := startCLIInstance(t, dir)
	if err := second.manager.Disable(cliFixture); err != nil {
		t.Fatal(err)
	}
	r := second.runCLICommandWith(t, "extension:"+cliFixture+":greet", actioncli.Arguments{"name": "x"})
	if r.Outcome != actioncli.Rejected || !strings.Contains(r.Message, "turned off") {
		t.Fatalf("response %+v", r)
	}
}

// Built-in actions such as the palette never take arguments.
func TestBuiltInActionsRefuseArguments(t *testing.T) {
	p := goldenPalette(t)
	p.Attach(&testWindow{})
	r := p.runActionCommandOnUI(shortcuts.PaletteID, actioncli.Arguments{"x": "1"})
	if r.Outcome != actioncli.Rejected || p.Visible() {
		t.Fatalf("palette with arguments: %+v visible=%v", r, p.Visible())
	}
}

// An app is launched from the cached app index, which the shortcut guard does not read. A request with arguments must
// still never reach it: arguments decide the route before any other target is tried.
func TestAppActionsRefuseArgumentsBeforeLaunching(t *testing.T) {
	p := goldenPalette(t)
	p.Attach(&testWindow{})
	shell, ok := p.ports.Shell.(*fake.Shell)
	if !ok {
		t.Fatalf("shell port %T is not the fake", p.ports.Shell)
	}
	appID := shortcuts.AppActionID(goldenApps()[0].Path)
	if r := p.runActionCommandOnUI(appID, actioncli.Arguments{"x": "1"}); r.Outcome != actioncli.Rejected {
		t.Fatalf("app with arguments: %+v", r)
	}
	if calls := shell.Calls(); len(calls) != 0 {
		t.Fatalf("an app launched for a request with arguments: %v", calls)
	}
	if r := p.runActionCommandOnUI(appID, nil); r.Outcome != actioncli.Completed || len(shell.Calls()) != 1 {
		t.Fatalf("the same app without arguments: %+v, calls %v", r, shell.Calls())
	}
}

// greetWithoutTimes is the fixture's source after an edit that drops the "times" argument from greet.
func greetWithoutTimes(t *testing.T) map[string][]byte {
	t.Helper()
	files := fixtureFiles(t, cliFixture)
	const declared = `{Name: "times", Type: api.ArgumentNumber},`
	if !strings.Contains(string(files["main.go"]), declared) {
		t.Fatal("the fixture no longer declares times")
	}
	files["main.go"] = []byte(strings.Replace(string(files["main.go"]), declared, "", 1))
	return files
}

// The extension is reinstalled under the same ID between the lookup and the run. The run is checked against the
// declarations of the load that runs it, so the stale lookup cannot hand "times" to a handler that dropped it.
func TestReloadBetweenLookupAndRunRefusesArgumentsTheNewLoadDoesNotDeclare(t *testing.T) {
	dir := t.TempDir()
	installCLIFixture(t, dir)
	second := startCLIInstance(t, dir)
	actionID := "extension:" + cliFixture + ":greet"
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	second.manager.CommandsStarted(ctx)
	stale, ok := second.app.extensionShortcutCommand(actionID)
	if !ok {
		t.Fatal("greet is not listed")
	}
	if err := second.manager.Install(cliFixture, greetWithoutTimes(t), true); err != nil {
		t.Fatalf("reinstall: %v", err)
	}
	if err := second.manager.WaitFor(ctx, cliFixture, func(status supervisor.Status) bool { return status.State == supervisor.StateRunning }); err != nil {
		t.Fatalf("the new load never ran: %v", err)
	}
	if r := second.app.runExtensionCommandWithArguments(actionID, stale, actioncli.Arguments{"name": "x", "times": "2"}); r.Outcome != actioncli.Started {
		t.Fatalf("the stale lookup still accepts times: %+v", r)
	}
	second.awaitNotification(t, `arguments refused: Command line greet has no argument "times"; nothing ran`)

	_, failure, err := second.manager.RunCommand(ctx, cliFixture, api.Invocation{Ref: api.ActionRef{ID: "greet"},
		Launch: api.LaunchContext{Arguments: map[string]string{"name": "x", "times": "2"}}})
	if err != nil || failure == nil || failure.Code != api.CodeInvalid {
		t.Fatalf("direct run after the reload: %+v %v", failure, err)
	}
}

// Only a command run checks arguments; a plain action run refuses them outright.
func TestPlainActionRunRefusesArguments(t *testing.T) {
	dir := t.TempDir()
	installCLIFixture(t, dir)
	second := startCLIInstance(t, dir)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, failure, err := second.manager.Run(ctx, cliFixture, api.Invocation{Ref: api.ActionRef{ID: "greet"},
		Launch: api.LaunchContext{Arguments: map[string]string{"name": "x"}}})
	if err != nil || failure == nil || !strings.Contains(failure.Message, "only a command takes arguments") {
		t.Fatalf("plain run with arguments: %+v %v", failure, err)
	}
}
