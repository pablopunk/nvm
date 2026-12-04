package real

import (
	"context"
	"errors"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// recordingLauncher is the scoped launcher over a recorded command runner whose answers are, in turn, failures.
func recordingLauncher(goos string, available bool, failures ...error) (scopedAppLauncher, *[][]string) {
	var commands [][]string
	instances := []string{"1f2e3d4c", "5a6b7c8d"}
	return scopedAppLauncher{
		goos:      goos,
		available: func() bool { return available },
		run: func(_ context.Context, name string, args ...string) error {
			commands = append(commands, append([]string{name}, args...))
			if len(failures) == 0 {
				return nil
			}
			failure := failures[0]
			failures = failures[1:]
			return failure
		},
		instance: func() string {
			next := instances[0]
			instances = instances[1:]
			return next
		},
	}, &commands
}

const editorEntry = "/usr/share/applications/org.example.editor-app.desktop"

func scopedLaunchCommand(instance string) []string {
	unit := `app-nevermind-org.example.editor\x2dapp-` + instance + ".scope"
	return []string{"systemd-run", "--user", "--scope", "--quiet", "--collect", "--unit=" + unit, "--",
		"systemd-cat", "--identifier=nevermind-launch", "--", "gio", "launch", "--", editorEntry}
}

// Nevermind starts a Linux app in a scope named for its desktop ID, and that scope is the one Quit attributes to the
// app: a process anywhere in it is the app's. gio reads the entry after "--", so no path reads as an option.
func TestALinuxLaunchMakesTheScopeQuitAttributesToTheApp(t *testing.T) {
	launcher, commands := recordingLauncher("linux", true)
	handled, err := launcher.launch(platform.App{Name: "Editor", Path: editorEntry})
	if !handled || err != nil {
		t.Fatalf("handled = %v, err = %v", handled, err)
	}
	if want := [][]string{scopedLaunchCommand("1f2e3d4c")}; !reflect.DeepEqual(*commands, want) {
		t.Fatalf("commands = %q, want %q", *commands, want)
	}
	group := "/user.slice/user-1000.slice/user@1000.service/app.slice/" + `app-nevermind-org.example.editor\x2dapp-1f2e3d4c.scope` + "/app"
	if !platform.ControlGroupLaunchedDesktopID(group, platform.DesktopFileID(editorEntry)) {
		t.Fatalf("Quit does not attribute %s to the app it launched", group)
	}
}

// Without an answering systemd manager, off Linux, for an app that is not a desktop entry, for an entry path that is
// relative, not clean or holds "$", the launch is left to the plain path, and nothing runs here.
func TestTheScopedLaunchStandsAsideWhereItCannotScope(t *testing.T) {
	for _, c := range []struct {
		goos      string
		available bool
		path      string
	}{
		{"linux", false, editorEntry},
		{"darwin", true, editorEntry},
		{"linux", true, "/opt/editor/editor"},
		{"linux", true, "usr/share/applications/org.example.editor-app.desktop"},
		{"linux", true, "/usr/share/applications/../applications/org.example.editor-app.desktop"},
		{"linux", true, "/usr/share/applications/kde/../org.example.editor-app.desktop"},
		{"linux", true, "/usr/share/applications/${HOME}.desktop"},
	} {
		launcher, commands := recordingLauncher(c.goos, c.available)
		if handled, _ := launcher.launch(platform.App{Path: c.path}); handled || len(*commands) != 0 {
			t.Fatalf("%+v: handled = %v, commands = %q", c, handled, *commands)
		}
	}
}

// A scope name already taken is refused before anything runs, so the launch tries once more under another name. Only
// systemd's message about that exact name counts; any other failure, a generic "already exists" included, is reported
// at once.
func TestAScopeNameAlreadyTakenIsRetriedOnce(t *testing.T) {
	taken := errors.New(`systemd-run: exit status 1: Failed to start transient scope unit: Unit app-nevermind-org.example.editor\x2dapp-1f2e3d4c.scope was already loaded or has a fragment file.`)
	launcher, commands := recordingLauncher("linux", true, taken)
	if handled, err := launcher.launch(platform.App{Path: editorEntry}); !handled || err != nil {
		t.Fatalf("handled = %v, err = %v", handled, err)
	}
	if want := [][]string{scopedLaunchCommand("1f2e3d4c"), scopedLaunchCommand("5a6b7c8d")}; !reflect.DeepEqual(*commands, want) {
		t.Fatalf("commands = %q, want %q", *commands, want)
	}
	for _, other := range []error{
		errors.New("gio: exit status 2"),
		errors.New("systemd-run: exit status 1: Failed to start transient scope unit: Unit app.scope already exists."),
		errors.New("systemd-run: exit status 1: Unit app-other-1.scope was already loaded or has a fragment file."),
	} {
		launcher, commands = recordingLauncher("linux", true, other)
		if handled, err := launcher.launch(platform.App{Path: editorEntry}); !handled || err == nil || len(*commands) != 1 {
			t.Fatalf("%v: handled = %v, err = %v, commands = %q", other, handled, err, *commands)
		}
	}
}

// A scoped launch that fails through Shell.LaunchApp reports it and never launches again outside the scope, since the
// app may have started; a launch the scope stands aside from goes the plain way.
func TestShellLaunchNeverRelaunchesAFailedScopedLaunchPlainly(t *testing.T) {
	scopes, plain := appScopes, plainLaunch
	t.Cleanup(func() { appScopes, plainLaunch = scopes, plain })
	var plainLaunches []string
	plainLaunch = func(app platform.App) error {
		plainLaunches = append(plainLaunches, app.Path)
		return nil
	}
	appScopes, _ = recordingLauncher("linux", true, errors.New("gio: exit status 2"))
	if err := (shell{}).LaunchApp(platform.App{Path: editorEntry}); err == nil || len(plainLaunches) != 0 {
		t.Fatalf("err = %v, plain launches = %v; want the failure and no plain launch", err, plainLaunches)
	}
	appScopes, _ = recordingLauncher("linux", false)
	if err := (shell{}).LaunchApp(platform.App{Path: editorEntry}); err != nil || len(plainLaunches) != 1 {
		t.Fatalf("err = %v, plain launches = %v; want one plain launch", err, plainLaunches)
	}
}

// A socket file proves nothing: the scoped launch runs only when the manager answers a request.
func TestTheManagerMustAnswerForAScopedLaunch(t *testing.T) {
	found := func(name string) (string, error) { return "/usr/bin/" + name, nil }
	var asked [][]string
	answer := func(err error) func(context.Context, string, ...string) error {
		return func(_ context.Context, name string, args ...string) error {
			asked = append(asked, append([]string{name}, args...))
			return err
		}
	}
	if systemdManagerAnswers(found, answer(errors.New("Failed to connect to bus"))) {
		t.Fatal("a manager that does not answer counts as available")
	}
	if !systemdManagerAnswers(found, answer(nil)) {
		t.Fatal("an answering manager counts as unavailable")
	}
	missing := func(name string) (string, error) { return "", errors.New("not found") }
	if systemdManagerAnswers(missing, answer(nil)) {
		t.Fatal("a missing systemd-run counts as available")
	}
	if want := []string{"systemctl", "--user", "show", "--property=Version"}; len(asked) != 2 || !reflect.DeepEqual(asked[0], want) {
		t.Fatalf("asked %q, want %q twice", asked, want)
	}
}

// An app that keeps the launch command's output open, as a child of gio does, never holds the launch: the command
// returns once gio itself ends.
func TestALaunchedAppHoldingTheOutputDoesNotHoldTheLaunch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the launch runs on Linux; Windows has no sh")
	}
	start := time.Now()
	err := runWithoutPipes(context.Background(), "sh", "-c", "sleep 20 & echo started; echo noise >&2; exit 0")
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Fatalf("the launch waited %s for the app that kept its output", elapsed)
	}
}

// A failed command carries the start of its error output.
func TestAFailedLaunchCommandSaysWhy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the launch runs on Linux; Windows has no sh")
	}
	err := runWithoutPipes(context.Background(), "sh", "-c", "echo 'Unit app.scope already exists.' >&2; exit 1")
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("err = %v", err)
	}
}

// A manager that answered stays available for the run; one that did not is asked again once the retry delay passed.
func TestOnlyAnAnsweringManagerIsRemembered(t *testing.T) {
	now := time.Unix(1000, 0)
	answers := []bool{false, true}
	asked := 0
	probe := &managerProbe{now: func() time.Time { return now }, probe: func() bool {
		asked++
		answer := answers[0]
		answers = answers[1:]
		return answer
	}}
	first, second := probe.answers(), probe.answers()
	if first || second || asked != 1 {
		t.Fatalf("a failed probe was not kept for the retry delay: asked %d times", asked)
	}
	now = now.Add(appScopeProbeRetry)
	third, fourth := probe.answers(), probe.answers()
	if !third || !fourth || asked != 2 {
		t.Fatalf("a failed probe was kept past the retry delay, or a success was not kept: asked %d times", asked)
	}
}
