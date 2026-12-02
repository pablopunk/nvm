//go:build darwin

package real

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// newScreenWindows names windows through the window port and captures them with the system screenshot tool.
func newScreenWindows(helper platform.Helper) platform.ScreenWindows {
	return macScreenWindows{windows: newWindowManager(helper), helper: helper, ownPID: os.Getpid()}
}

// macScreenWindows captures one window by its window number. The system tool draws that window alone, whatever lies
// over it, so the palette is never in the picture.
type macScreenWindows struct {
	windows platform.WindowManager
	helper  platform.Helper
	ownPID  int
}

// Identify names the focused window of the app in front, and the app's own name.
func (s macScreenWindows) Identify(ctx context.Context, hint platform.ScreenWindowHint) (platform.ScreenWindow, error) {
	if hint.App.PID == 0 || hint.App.PID == s.ownPID {
		return platform.ScreenWindow{}, platform.ErrConflict
	}
	record, err := s.windows.FocusedWindow(ctx, hint.App.PID)
	if err != nil {
		return platform.ScreenWindow{}, screenWindowError(err)
	}
	name := hint.App.Name
	if name == "" {
		name = s.appName(ctx, hint.App.PID)
	}
	appID := record.BundleID
	if appID == "" {
		appID = hint.App.BundleID
	}
	return platform.ScreenWindow{AppName: name, AppID: appID, PID: hint.App.PID, Key: record.Key, Title: record.Title}, nil
}

// appName is the running app's name, or "" when the system does not list it.
func (s macScreenWindows) appName(ctx context.Context, pid int) string {
	apps, err := s.windows.RunningApps(ctx)
	if err != nil {
		return ""
	}
	for _, app := range apps {
		if app.PID == pid {
			return app.Name
		}
	}
	return ""
}

// CaptureWindow saves the window once it is still listed for the same process. Without Screen Recording access the
// system tool cannot make an image of another app's window, which is reported as ErrDenied.
func (s macScreenWindows) CaptureWindow(ctx context.Context, window platform.ScreenWindow, dst string) error {
	if window.PID == s.ownPID {
		return platform.ErrConflict
	}
	number, ok := macWindowNumber(window)
	if !ok || !s.stillListed(ctx, window) {
		return platform.ErrTargetGone
	}
	result, err := s.helper.Run(ctx, screencapture, []string{"-x", "-o", "-l", number, dst}, nil)
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		if strings.Contains(string(result.Stderr), "could not create image") {
			return fmt.Errorf("screen recording is not allowed: %w", platform.ErrDenied)
		}
		return errors.New(recognitionFailure(result.Stderr))
	}
	return nil
}

// macWindowNumber reads the window number out of the window's key, which must name the window's own process.
func macWindowNumber(window platform.ScreenWindow) (string, bool) {
	pid, number, found := strings.Cut(window.Key, ":")
	if !found || pid != strconv.Itoa(window.PID) {
		return "", false
	}
	if _, err := strconv.ParseUint(number, 10, 32); err != nil {
		return "", false
	}
	return number, true
}

func (s macScreenWindows) stillListed(ctx context.Context, window platform.ScreenWindow) bool {
	records, err := s.windows.Windows(ctx, window.PID)
	if err != nil {
		return false
	}
	for _, record := range records {
		if record.Key == window.Key {
			return true
		}
	}
	return false
}

// screenWindowError maps the window port's failures onto the screen window contract.
func screenWindowError(err error) error {
	var windowErr *platform.WindowError
	if errors.As(err, &windowErr) {
		switch windowErr.Code {
		case platform.WindowErrorDenied:
			return platform.ErrDenied
		case platform.WindowErrorNoWindow, platform.WindowErrorTargetLost:
			return platform.ErrNotFound
		}
	}
	return err
}
