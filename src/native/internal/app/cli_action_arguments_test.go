package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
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

// The extension's process refuses what the command does not declare, before its handler runs, and the command line
// hears the refusal.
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

// reinstallAndAwaitRunning replaces the fixture's source under the same ID and waits until the new load runs.
func (c cliInstance) reinstallAndAwaitRunning(t *testing.T, ctx context.Context, files map[string][]byte) {
	t.Helper()
	if err := c.manager.Install(cliFixture, files, true); err != nil {
		t.Fatalf("reinstall: %v", err)
	}
	if err := c.manager.WaitFor(ctx, cliFixture, func(status supervisor.Status) bool { return status.State == supervisor.StateRunning }); err != nil {
		t.Fatalf("the new load never ran: %v", err)
	}
}

// The extension is reinstalled under the same ID between the lookup and the run. The child that runs the command
// decides with its own declarations, so the stale lookup cannot hand "times" to a handler that dropped it.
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
	second.reinstallAndAwaitRunning(t, ctx, greetWithoutTimes(t))
	routed := second.app.runExtensionCommandWithArguments(actionID, stale, actioncli.Arguments{"name": "x", "times": "2"})
	r := awaitArgumentRun(ctx, routed, time.Minute)
	if r.Outcome != actioncli.Rejected || !strings.Contains(r.Message, `no argument "times"`) || !strings.Contains(r.Message, "nothing ran") {
		t.Fatalf("stale lookup after the reload: %+v", r)
	}
	if shown := second.notifier.Shown(); len(shown) != 0 {
		t.Fatalf("the refused run reached the handler or was notified: %v", shown)
	}
	_, failure, err := second.manager.RunCommand(ctx, cliFixture, api.Invocation{Ref: api.ActionRef{ID: "greet"},
		Launch: api.LaunchContext{Arguments: map[string]string{"name": "x", "times": "2"}}})
	if err != nil || failure == nil || failure.Code != api.CodeArgumentsRefused {
		t.Fatalf("direct run after the reload: %+v %v", failure, err)
	}
}

// The lookup was made against a load that did not declare "times"; the load that runs does. The host no longer
// judges by its cached schema, so the valid input runs, canonicalized by the child.
func TestStaleLookupCanNoLongerRefuseInputTheRunningLoadAccepts(t *testing.T) {
	dir := t.TempDir()
	first := startCLIInstance(t, dir)
	if err := first.manager.Install(cliFixture, greetWithoutTimes(t), true); err != nil {
		t.Fatalf("install: %v", err)
	}
	first.manager.CommandsStarted(context.Background())
	first.stop()
	second := startCLIInstance(t, dir)
	actionID := "extension:" + cliFixture + ":greet"
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	second.manager.CommandsStarted(ctx)
	stale, ok := second.app.extensionShortcutCommand(actionID)
	if !ok || len(stale.command.Arguments) != 2 {
		t.Fatalf("the stale lookup should not declare times: %+v", stale.command.Arguments)
	}
	second.reinstallAndAwaitRunning(t, ctx, fixtureFiles(t, cliFixture))
	r := awaitArgumentRun(ctx, second.app.runExtensionCommandWithArguments(actionID, stale, actioncli.Arguments{"name": "Ada", "times": "2.50"}), time.Minute)
	if r.Outcome != actioncli.Started {
		t.Fatalf("valid input for the running load: %+v", r)
	}
	second.awaitNotification(t, "greeted Ada x2.5 loud=false via command-line")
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
	if err != nil || failure == nil || failure.Code != api.CodeArgumentsRefused || !strings.Contains(failure.Message, "only a command takes arguments") {
		t.Fatalf("plain run with arguments: %+v %v", failure, err)
	}
}

// The extension is busy with another request when a run with arguments arrives, so it cannot confirm in time. The
// command line must say the run is unconfirmed, never that it started; the run still happens once the slot frees.
func TestBusyExtensionLeavesAnArgumentRunUnconfirmed(t *testing.T) {
	dir := t.TempDir()
	installCLIFixture(t, dir)
	second := startCLIInstance(t, dir)
	if r := second.runCLICommand(t, "extension:"+cliFixture+":ping"); r.Outcome != actioncli.Started {
		t.Fatalf("ping: %+v", r)
	}
	second.awaitPing(t)
	if r := second.runCLICommand(t, "extension:"+cliFixture+":hold"); r.Outcome != actioncli.Started {
		t.Fatalf("hold: %+v", r)
	}
	time.Sleep(500 * time.Millisecond) // the warm child takes hold into its only slot well within this
	second.app.argumentAckWait = 500 * time.Millisecond
	r := second.runCLICommandWith(t, "extension:"+cliFixture+":greet", actioncli.Arguments{"name": "Ada"})
	if r.Outcome != actioncli.Unconfirmed || !strings.Contains(r.Message, "may or may not run") {
		t.Fatalf("a run queued behind a busy extension answered %+v", r)
	}
	second.awaitNotification(t, "held")
	second.awaitNotification(t, "greeted Ada x0 loud=false via command-line")
}

// The answer comes from the reported outcome alone: started on acceptance even when a refusal-coded failure follows,
// and unconfirmed when nothing is reported in time.
func TestArgumentRunAnswersOnTheReportedOutcome(t *testing.T) {
	outcomes := make(chan protocol.ArgumentsOutcome, 1)
	outcomes <- protocol.ArgumentsOutcome{Accepted: true}
	routed := routedActionCommand{response: actioncli.Response{Outcome: actioncli.Opened}, outcomes: outcomes}
	if r := awaitArgumentRun(context.Background(), routed, time.Second); r.Outcome != actioncli.Opened {
		t.Fatalf("accepted run: %+v", r)
	}
	silent := routedActionCommand{response: actioncli.Response{Outcome: actioncli.Started}, outcomes: make(chan protocol.ArgumentsOutcome)}
	if r := awaitArgumentRun(context.Background(), silent, 10*time.Millisecond); r.Outcome != actioncli.Unconfirmed {
		t.Fatalf("silent run: %+v", r)
	}
	for failure, want := range map[*api.Failure]actioncli.Outcome{
		{Code: api.CodeArgumentsRefused, Message: "arguments refused: x"}: actioncli.Rejected,
		{Code: api.CodeUnavailable, Message: "stopped"}:                   actioncli.Failed,
	} {
		if r := answerOfArgumentRun(actioncli.Response{Outcome: actioncli.Started}, protocol.ArgumentsOutcome{Failure: failure}); r.Outcome != want {
			t.Errorf("%s: %+v", failure.Code, r)
		}
	}
}

// A refusal closes the palette only while the page the run opened is still its own.
func TestRefusalClosesOnlyThePageTheRunStillOwns(t *testing.T) {
	p := goldenPalette(t)
	p.Attach(&testWindow{})
	refused := &api.Failure{Code: api.CodeArgumentsRefused, Message: "arguments refused: x"}
	p.Show()
	p.closeRefusedArgumentRun(refused, false)
	if !p.Visible() {
		t.Fatal("a refusal closed a page the user had replaced")
	}
	p.closeRefusedArgumentRun(&api.Failure{Code: api.CodeInvalid, Message: "handler failed"}, true)
	if !p.Visible() {
		t.Fatal("a handler failure closed the palette")
	}
	p.closeRefusedArgumentRun(refused, true)
	if p.Visible() {
		t.Fatal("a refusal left the run's own page open")
	}
}

// A handler that returns the error of a refusal fails as invalid input: only the check before the handler can say
// that nothing ran.
func TestAHandlerCannotClaimThatNothingRan(t *testing.T) {
	dir := t.TempDir()
	installCLIFixture(t, dir)
	second := startCLIInstance(t, dir)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, failure, err := second.manager.RunCommand(ctx, cliFixture, api.Invocation{Ref: api.ActionRef{ID: "mimic"}})
	if err != nil || failure == nil || failure.Code != api.CodeInvalid {
		t.Fatalf("handler refusal: %+v %v", failure, err)
	}
}
