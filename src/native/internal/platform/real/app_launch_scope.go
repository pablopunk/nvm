package real

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// appScopeLaunchTimeout bounds the launch command, which returns once the app has started.
const appScopeLaunchTimeout = 15 * time.Second

// scopedAppLauncher starts a Linux app's desktop entry in its own systemd scope, named as GNOME Shell names its own
// (app-nevermind-<escaped desktop ID>-<n>.scope), so the app's processes can be told from every other process of the
// user, as Quit needs. GIO's launch through GTK leaves the app in Nevermind's own control group, so the scope is made
// around the launch: systemd-run creates it and runs gio launch inside it, and every process the app starts stays in it.
type scopedAppLauncher struct {
	goos string
	// available reports whether the user's systemd and the commands the launch runs are there.
	available func() bool
	// run runs a command to its end and returns its failure with its output.
	run func(ctx context.Context, name string, args ...string) error
	// instance is a fresh scope instance, without a dash.
	instance func() string
}

// appScopes is the launcher LaunchApp uses.
var appScopes = scopedAppLauncher{goos: runtime.GOOS, available: userSystemdAvailable, run: runToEnd, instance: randomScopeInstance}

// launch starts app in its own scope and reports whether it handled the launch. It does not handle an app that is not
// a desktop entry, a system other than Linux, or a session without the user's systemd: the caller then launches it as
// before, and Quit cannot tell that app's processes apart, so it refuses rather than guesses.
func (l scopedAppLauncher) launch(app platform.App) (bool, error) {
	id := platform.DesktopFileID(app.Path)
	if l.goos != "linux" || id == "" || !l.available() {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), appScopeLaunchTimeout)
	defer cancel()
	unit := platform.AppLaunchScope(platform.NevermindLaunchUnitLauncher, id, l.instance())
	return true, l.run(ctx, "systemd-run", "--user", "--scope", "--quiet", "--collect", "--unit="+unit, "--", "gio", "launch", app.Path)
}

// userSystemdAvailable reports whether the user's systemd manager listens and systemd-run and gio are installed.
func userSystemdAvailable() bool {
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeDir == "" {
		return false
	}
	if _, err := os.Stat(filepath.Join(runtimeDir, "systemd", "private")); err != nil {
		return false
	}
	for _, command := range []string{"systemd-run", "gio"} {
		if _, err := exec.LookPath(command); err != nil {
			return false
		}
	}
	return true
}

func runToEnd(ctx context.Context, name string, args ...string) error {
	output, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(output)))
	}
	return nil
}

// randomScopeInstance is eight hex digits: unique enough among one user's launches, and without a dash.
func randomScopeInstance() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
