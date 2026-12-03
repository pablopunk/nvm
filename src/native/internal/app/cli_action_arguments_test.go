package app

import (
	"context"
	"strings"
	"testing"
	"time"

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
