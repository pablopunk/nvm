package real

import (
	"context"
	"errors"
	"strconv"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/swifthelper"
)

// macScreenHelperCommand is the helper command that reads the system window list and the Screen Recording status,
// without Accessibility.
const macScreenHelperCommand = "screen"

// macWindowScreenshotTool is the system screenshot tool, which saves one window by number.
const macWindowScreenshotTool = "/usr/sbin/screencapture"

// macScreenWindows samples the frontmost window of an app from the system window list and captures it by number. The
// system tool draws that window alone, whatever lies over it, so the palette is never in the picture.
type macScreenWindows struct {
	helper macHelper
	ownPID int
}

// macScreenWindow is the helper's answer for the frontmost window of an app.
type macScreenWindow struct {
	Window uint32 `json:"window"`
	PID    int    `json:"pid"`
	Launch int64  `json:"launch"`
	App    string `json:"app"`
	Title  string `json:"title"`
}

// macScreenWindowState is the helper's answer for a window that still exists, on screen, for the same launch.
type macScreenWindowState struct {
	Title string `json:"title"`
}

// Front names the frontmost on-screen window of app from the window list alone, so the summon never waits on
// Accessibility.
func (s macScreenWindows) Front(ctx context.Context, app platform.WindowApp) (platform.ScreenWindow, error) {
	if app.PID <= 0 || app.PID == s.ownPID {
		return platform.ScreenWindow{}, platform.ErrConflict
	}
	envelope, err := s.helper.runCommand(ctx, macScreenHelperCommand, "front", strconv.Itoa(app.PID))
	if err != nil {
		return platform.ScreenWindow{}, err
	}
	if err := screenEnvelopeError(envelope); err != nil {
		return platform.ScreenWindow{}, err
	}
	front, err := swifthelper.Decode[macScreenWindow](envelope)
	if err != nil || front.PID != app.PID || front.Window == 0 {
		return platform.ScreenWindow{}, swifthelper.ErrUnreadable
	}
	return platform.ScreenWindow{AppName: firstNonEmpty(front.App, app.Name), AppID: app.BundleID, PID: front.PID,
		Launch: front.Launch, Number: front.Window, Title: front.Title}, nil
}

// CaptureWindow checks the window against what the user was asked about, then saves it. Every check runs in the helper
// before the screenshot tool starts, and the capture is admitted only while ctx is live.
func (s macScreenWindows) CaptureWindow(ctx context.Context, window platform.ScreenWindow, dst string) error {
	if window.PID <= 0 || window.PID == s.ownPID || window.Number == 0 {
		return platform.ErrConflict
	}
	if err := s.checkStillTheAskedWindow(ctx, window); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	result, err := s.helper.helper.Run(ctx, macWindowScreenshotTool, macWindowCaptureArgs(window, dst), nil)
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return errMacWindowCaptureFailed
	}
	return nil
}

// errMacWindowCaptureFailed is a failed screenshot after every check passed. Its stderr is not read: it is no status.
var errMacWindowCaptureFailed = errors.New("the window capture failed")

// macWindowCaptureArgs saves the window alone, silently and without its shadow. The tool writes only to a file.
func macWindowCaptureArgs(window platform.ScreenWindow, dst string) []string {
	return []string{"-x", "-o", "-l", strconv.FormatUint(uint64(window.Number), 10), dst}
}

// checkStillTheAskedWindow fails closed unless Screen Recording is granted and the window still exists for the same
// process launch, is on screen and keeps the title the user was asked about.
func (s macScreenWindows) checkStillTheAskedWindow(ctx context.Context, window platform.ScreenWindow) error {
	envelope, err := s.helper.runCommand(ctx, macScreenHelperCommand, "check", strconv.Itoa(window.PID),
		strconv.FormatUint(uint64(window.Number), 10), strconv.FormatInt(window.Launch, 10))
	if err != nil {
		return err
	}
	if err := screenEnvelopeError(envelope); err != nil {
		return err
	}
	state, err := swifthelper.Decode[macScreenWindowState](envelope)
	if err != nil {
		return swifthelper.ErrUnreadable
	}
	if state.Title != window.Title {
		return platform.ErrTargetChanged
	}
	return nil
}

// screenEnvelopeError maps the screen helper's codes onto the screen window contract; an unknown failure stays apart
// from a refused access and from a lost window.
func screenEnvelopeError(envelope swifthelper.Envelope) error {
	switch envelope.Code {
	case swifthelper.CodeOK:
		return nil
	case swifthelper.CodeDenied:
		return platform.ErrDenied
	case swifthelper.CodeNoWindow:
		return platform.ErrNotFound
	case swifthelper.CodeTargetLost:
		return platform.ErrTargetGone
	}
	return envelope.Err()
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
