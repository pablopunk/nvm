package real

import (
	"context"
	"strconv"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/swifthelper"
)

// macScreenHelperCommand is the helper command that names an app's frontmost window from the system window list and
// captures one window by number, without Accessibility.
const macScreenHelperCommand = "screen"

// macScreenCaptureWritten is the capture outcome of a window that kept its identity, its place on screen and its title
// before and after the capture, and whose picture was written.
const macScreenCaptureWritten = "written"

// macScreenWindows resolves the frontmost window of an app and captures it by number in the helper. The helper draws
// that window alone, whatever lies over it, so the palette is never in the picture.
type macScreenWindows struct {
	helper macHelper
	ownPID int
}

// macScreenWindow is the helper's answer for the frontmost visible window of an app. Normal is false when that window
// is not a normal window, such as a floating panel or a sheet.
type macScreenWindow struct {
	Window uint32 `json:"window"`
	PID    int    `json:"pid"`
	Launch int64  `json:"launch"`
	App    string `json:"app"`
	Title  string `json:"title"`
	Normal bool   `json:"normal"`
}

// macScreenCapture is the helper's answer for a capture: written, or why the picture was discarded.
type macScreenCapture struct {
	Outcome string `json:"outcome"`
}

// ResolveFront names the frontmost visible window of app from the window list alone, checking the app is still the
// same bundle, so the question never waits on Accessibility.
func (s macScreenWindows) ResolveFront(ctx context.Context, app platform.WindowApp) (platform.ScreenWindow, error) {
	if app.PID <= 0 || app.PID == s.ownPID {
		return platform.ScreenWindow{}, platform.ErrConflict
	}
	envelope, err := s.helper.runCommand(ctx, macScreenHelperCommand, "resolve", strconv.Itoa(app.PID), app.BundleID)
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
	if !front.Normal {
		return platform.ScreenWindow{}, platform.ErrTargetAmbiguous
	}
	return platform.ScreenWindow{AppName: firstNonEmpty(front.App, app.Name), AppID: app.BundleID, PID: front.PID,
		Launch: front.Launch, Number: front.Window, Title: front.Title}, nil
}

// CaptureWindow validates, captures, validates again and writes the window in one helper process. The title the user
// was asked about goes in on standard input, never in the process's arguments.
func (s macScreenWindows) CaptureWindow(ctx context.Context, window platform.ScreenWindow, dst string) error {
	if window.PID <= 0 || window.PID == s.ownPID || window.Number == 0 {
		return platform.ErrConflict
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	envelope, err := s.helper.runCommandWithInput(ctx, []byte(window.Title), macScreenHelperCommand, "capture",
		strconv.Itoa(window.PID), strconv.FormatInt(window.Launch, 10), strconv.FormatUint(uint64(window.Number), 10), dst)
	if err != nil {
		return err
	}
	if err := screenEnvelopeError(envelope); err != nil {
		return err
	}
	capture, err := swifthelper.Decode[macScreenCapture](envelope)
	if err != nil {
		return swifthelper.ErrUnreadable
	}
	if capture.Outcome != macScreenCaptureWritten {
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
