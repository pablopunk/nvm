package real

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// Bounds of the scoped launch: the launch command returns once the app has started, the manager probe answers at
// once, and an app that keeps the command's output open never holds the launch past the wait delay.
const (
	appScopeLaunchTimeout = 15 * time.Second
	appScopeProbeTimeout  = 3 * time.Second
	appScopeWaitDelay     = 2 * time.Second
	appScopeErrorBytes    = 4 << 10
	// appScopeProbeRetry is how long a manager that did not answer stays unavailable before it is asked again.
	appScopeProbeRetry = 30 * time.Second
)

// scopedAppLauncher starts a Linux app's desktop entry in its own systemd scope, named as GNOME Shell names its own
// (app-nevermind-<escaped desktop ID>-<n>.scope), so the app's processes can be told from every other process of the
// user, as Quit needs. GIO's launch through GTK leaves the app in Nevermind's own control group, so the scope is made
// around the launch: systemd-run creates it and runs gio launch inside it, and every process gio starts stays in it.
// systemd-cat gives gio, and the app after it, the journal as its output, so the app keeps no file of Nevermind's.
// An entry with DBusActivatable=true may be started by the bus instead, in the bus's own unit; Quit then cannot tell
// its processes apart and refuses it.
type scopedAppLauncher struct {
	goos string
	// available reports, once per run of Nevermind, whether the user's systemd manager answers and systemd-run and gio
	// are installed.
	available func() bool
	// run runs a command to its end and returns its failure with the start of its error output.
	run func(ctx context.Context, name string, args ...string) error
	// instance is a fresh scope instance, without a dash.
	instance func() string
}

// appScopes is the scoped launcher LaunchApp uses, and plainLaunch the launch it falls back on where it stands aside.
var (
	appScopes   = scopedAppLauncher{goos: runtime.GOOS, available: (&managerProbe{probe: userSystemdAnswers, now: time.Now}).answers, run: runWithoutPipes, instance: randomScopeInstance}
	plainLaunch = func(app platform.App) error {
		return mygo.Shell.LaunchApp(mygo.InstalledApp{Name: app.Name, ID: app.ID, Path: app.Path})
	}
)

// unitTakenMessage ends how systemd-run (v255 and later) says a scope name is taken: "Unit <name> was already loaded or
// has a fragment file."
const unitTakenMessage = " was already loaded or has a fragment file"

// launch starts app in its own scope and reports whether it handled the launch. It stands aside, before anything runs,
// for a system other than Linux, an entry path that is not absolute and clean or that holds a "$" (which some
// systemd-run versions expand), an entry with no desktop file ID, or a session whose systemd manager does not answer:
// the caller launches it as before, and Quit then refuses that app rather than guessing. Once it runs the scoped
// launch it never falls back, since the app may already have started; a scope name already taken is retried once with
// another instance, as systemd refuses it before it runs anything.
func (l scopedAppLauncher) launch(app platform.App) (bool, error) {
	id := platform.DesktopFileID(app.Path)
	if l.goos != "linux" || id == "" || strings.Contains(app.Path, "$") || !l.available() {
		return false, nil
	}
	unit, err := l.launchInScope(app.Path, id)
	if err != nil && strings.Contains(err.Error(), unit+unitTakenMessage) {
		_, err = l.launchInScope(app.Path, id)
	}
	return true, err
}

// launchInScope runs the launch in a scope of a fresh name, and returns the name.
func (l scopedAppLauncher) launchInScope(entry, id string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), appScopeLaunchTimeout)
	defer cancel()
	unit := platform.AppLaunchScope(platform.NevermindLaunchUnitLauncher, id, l.instance())
	return unit, l.run(ctx, "systemd-run", "--user", "--scope", "--quiet", "--collect", "--unit="+unit, "--",
		"systemd-cat", "--identifier=nevermind-launch", "--", "gio", "launch", "--", entry)
}

// managerProbe remembers that the user's systemd manager answered for the rest of the run, and that it did not for
// appScopeProbeRetry only, so a manager that starts late is used once it answers.
type managerProbe struct {
	probe func() bool
	now   func() time.Time

	mu       sync.Mutex
	answered bool
	failedAt time.Time
}

func (p *managerProbe) answers() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.answered {
		return true
	}
	if !p.failedAt.IsZero() && p.now().Sub(p.failedAt) < appScopeProbeRetry {
		return false
	}
	p.answered = p.probe()
	if !p.answered {
		p.failedAt = p.now()
	}
	return p.answered
}

// userSystemdAnswers reports whether systemd-run and gio are installed and the user's systemd manager answers a
// request, which a socket file left behind by an ended session does not.
func userSystemdAnswers() bool {
	return systemdManagerAnswers(exec.LookPath, runWithoutPipes)
}

func systemdManagerAnswers(lookPath func(string) (string, error), run func(ctx context.Context, name string, args ...string) error) bool {
	for _, command := range []string{"systemd-run", "systemd-cat", "gio", "systemctl"} {
		if _, err := lookPath(command); err != nil {
			return false
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), appScopeProbeTimeout)
	defer cancel()
	return run(ctx, "systemctl", "--user", "show", "--property=Version") == nil
}

// runWithoutPipes runs a command to its end with no pipe a child could hold open: its output goes to the null device
// and its errors to a temporary file, whose start the failure carries. An app the command leaves running with those
// files never holds the launch, and the wait gives up WaitDelay after the command itself ends.
func runWithoutPipes(ctx context.Context, name string, args ...string) error {
	errorOutput, err := os.CreateTemp("", "nvm-launch-*")
	if err != nil {
		return err
	}
	defer func() {
		_ = errorOutput.Close()
		_ = os.Remove(errorOutput.Name())
	}()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, errorOutput
	cmd.WaitDelay = appScopeWaitDelay
	runErr := cmd.Run()
	if runErr == nil || errors.Is(runErr, exec.ErrWaitDelay) {
		return nil
	}
	return fmt.Errorf("%s: %w: %s", name, runErr, strings.TrimSpace(firstBytes(errorOutput, appScopeErrorBytes)))
}

// firstBytes is the start of a file, at most limit bytes.
func firstBytes(file *os.File, limit int64) string {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return ""
	}
	data, _ := io.ReadAll(io.LimitReader(file, limit))
	return string(data)
}

// randomScopeInstance is eight hex digits: unique enough among one user's launches, and without a dash.
func randomScopeInstance() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
