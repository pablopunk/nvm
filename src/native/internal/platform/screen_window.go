package platform

import (
	"context"
	"errors"
)

// ScreenWindow names exactly one window of another app, resolved for a read the user is about to be asked about. It
// never holds any pixels.
type ScreenWindow struct {
	AppName string
	// AppID is the app's stable identity: the bundle ID on macOS.
	AppID string
	PID   int
	// Launch is when the owning process started, so a later process given the same PID never matches.
	Launch int64
	// Number is the system's number for the window.
	Number uint32
	// Title is the window's title as the user was asked about it; a read refuses once the title is another. It is empty
	// where the system names no title, such as without Screen Recording access.
	Title string
}

// DisplayName is the app's name for questions and messages, falling back to its identity.
func (w ScreenWindow) DisplayName() string {
	if w.AppName != "" {
		return w.AppName
	}
	if w.AppID != "" {
		return w.AppID
	}
	return "the app in front"
}

// ErrTargetChanged is returned when the target still exists but no longer matches what the user was asked about,
// such as a window whose title changed.
var ErrTargetChanged = errors.New("platform: the target changed after the user was asked")

// ErrTargetAmbiguous is returned when no single target can be named with certainty, such as an app whose frontmost
// window is a floating panel or a sheet rather than a normal window.
var ErrTargetAmbiguous = errors.New("platform: the target is ambiguous")

// ScreenWindows is the intent "name the exact window in front of an app the palette opened over, and capture that
// window alone, so the text it shows can be read".
//
// Per-OS contract: macOS resolves the window from the system window list in the helper, with no Accessibility wait,
// and captures it by window number in the same helper process, which draws that window alone, so no other window, the
// palette included, is in the picture; Screen Recording access is needed for the capture. Nothing runs when the palette
// opens: the app is the one the palette already recorded. Linux, Windows and every other system return nil and omit
// CapabilityScreenWindowCapture: an X11 capture cannot keep other windows' pixels out of the picture on a server
// without compositing.
type ScreenWindows interface {
	// ResolveFront names the frontmost visible window of app without reading any pixels. It fails when app is none or
	// Nevermind (ErrConflict), when the app quit or another app has its PID (ErrTargetGone), when the app shows no window
	// on screen (ErrNotFound), and when its frontmost visible window is not a normal window, such as a floating panel
	// or a sheet (ErrTargetAmbiguous).
	ResolveFront(ctx context.Context, app WindowApp) (ScreenWindow, error)
	// CaptureWindow writes a PNG of window alone to dst, an empty file the caller created and removes, in one
	// operation. Before the capture it checks that Screen Recording is granted (ErrDenied), that the window still exists
	// for the same process launch, is on screen and is a normal window (ErrTargetGone), and that its title is still
	// window.Title (ErrTargetChanged). After the capture it checks all of them again and writes nothing when any
	// changed. It returns ctx's error, without capturing, once ctx is done before the capture starts.
	CaptureWindow(ctx context.Context, window ScreenWindow, dst string) error
}
