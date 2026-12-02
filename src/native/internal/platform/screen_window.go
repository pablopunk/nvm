package platform

import (
	"context"
	"errors"
)

// ScreenWindow names exactly one window of another app that a summon opened over. It never holds any pixels.
type ScreenWindow struct {
	AppName string
	// AppID is the app's stable identity: the bundle ID on macOS.
	AppID string
	PID   int
	// Launch is when the owning process started, so a later process given the same PID never matches.
	Launch int64
	// Number is the system's number for the window.
	Number uint32
	// Title is the window's title as the user was asked about it; a read refuses once the title is another.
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

// ScreenWindows is the intent "record the exact window the palette opens over, so the text it shows can be read later
// from that window alone".
//
// Per-OS contract: macOS samples the frontmost on-screen window of the app in front from the system window list, with
// no Accessibility wait, and captures it by window number with the system screenshot tool, which draws that window
// alone, so no other window, the palette included, is in the picture; Screen Recording access is needed. Linux,
// Windows and every other system return nil and omit CapabilityScreenWindowCapture: an X11 capture cannot keep other
// windows' pixels out of the picture on a server without compositing.
type ScreenWindows interface {
	// Front names the frontmost on-screen window of app at once, without reading any pixels. It fails when app is none
	// or Nevermind (ErrConflict), and when the app shows no window on screen (ErrNotFound).
	Front(ctx context.Context, app WindowApp) (ScreenWindow, error)
	// CaptureWindow writes a PNG of window alone to dst, an empty file the caller created and removes. It first checks
	// that the window still exists for the same process launch and is on screen (ErrTargetGone otherwise), that its title
	// is still window.Title (ErrTargetChanged otherwise), and that Screen Recording is granted (ErrDenied otherwise).
	// Just before the capture starts it returns ctx's error once ctx is done.
	CaptureWindow(ctx context.Context, window ScreenWindow, dst string) error
}
