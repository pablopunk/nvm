package real

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// recordingLauncher is the scoped launcher over a recorded command runner.
func recordingLauncher(goos string, available bool, fail error) (scopedAppLauncher, *[][]string) {
	var commands [][]string
	return scopedAppLauncher{
		goos:      goos,
		available: func() bool { return available },
		run: func(_ context.Context, name string, args ...string) error {
			commands = append(commands, append([]string{name}, args...))
			return fail
		},
		instance: func() string { return "1f2e3d4c" },
	}, &commands
}

const editorEntry = "/usr/share/applications/org.example.editor-app.desktop"

// Nevermind starts a Linux app in a scope named for its desktop ID, and that scope is the one Quit attributes to the
// app: a process anywhere in it is the app's.
func TestALinuxLaunchMakesTheScopeQuitAttributesToTheApp(t *testing.T) {
	launcher, commands := recordingLauncher("linux", true, nil)
	handled, err := launcher.launch(platform.App{Name: "Editor", Path: editorEntry})
	if !handled || err != nil {
		t.Fatalf("handled = %v, err = %v", handled, err)
	}
	unit := `app-nevermind-org.example.editor\x2dapp-1f2e3d4c.scope`
	want := [][]string{{"systemd-run", "--user", "--scope", "--quiet", "--collect", "--unit=" + unit, "--", "gio", "launch", editorEntry}}
	if !reflect.DeepEqual(*commands, want) {
		t.Fatalf("commands = %q, want %q", *commands, want)
	}
	group := "/user.slice/user-1000.slice/user@1000.service/app.slice/" + unit + "/app"
	if !platform.ControlGroupLaunchedDesktopID(group, platform.DesktopFileID(editorEntry)) {
		t.Fatalf("Quit does not attribute %s to the app it launched", group)
	}
}

// Without the user's systemd, off Linux, or for an app that is not a desktop entry, the launch is left to the plain
// path, and nothing runs here.
func TestTheScopedLaunchStandsAsideWhereItCannotScope(t *testing.T) {
	for _, c := range []struct {
		goos      string
		available bool
		path      string
	}{
		{"linux", false, editorEntry},
		{"darwin", true, editorEntry},
		{"linux", true, "/opt/editor/editor"},
	} {
		launcher, commands := recordingLauncher(c.goos, c.available, nil)
		if handled, _ := launcher.launch(platform.App{Path: c.path}); handled || len(*commands) != 0 {
			t.Fatalf("%+v: handled = %v, commands = %q", c, handled, *commands)
		}
	}
}

// A scoped launch that fails reports it and does not launch again outside the scope.
func TestAFailedScopedLaunchIsReported(t *testing.T) {
	launcher, commands := recordingLauncher("linux", true, errors.New("systemd-run: exit status 1"))
	handled, err := launcher.launch(platform.App{Path: editorEntry})
	if !handled || err == nil || len(*commands) != 1 {
		t.Fatalf("handled = %v, err = %v, commands = %q", handled, err, *commands)
	}
}
