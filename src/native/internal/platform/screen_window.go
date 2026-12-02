package platform

import "context"

// ScreenWindow names one window of another app that a summon opened over. It never holds any pixels.
type ScreenWindow struct {
	AppName string
	// AppID is the app's stable identity: the bundle ID on macOS, the WM_CLASS class on X11.
	AppID string
	PID   int
	// Key is the window port's key for the window, "<PID>:<system window number>".
	Key   string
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

// ScreenWindowHint is what the palette knew of the window it opened over: the app in front and, where the palette
// itself took the keyboard from a window (X11), that window's system number.
type ScreenWindowHint struct {
	App    WindowApp
	Window string
}

// ScreenWindows is the intent "record the window the palette opens over, so the text it shows can be read later from
// that window alone".
//
// Per-OS contract: macOS names the focused window of the app found in front and captures it by window number with the
// system screenshot tool, which draws that window alone, so no other window, the palette included, is in the picture;
// Screen Recording access is needed. Linux X11 names the window that had the keyboard before the palette took it and
// captures it by window ID; any part of a Nevermind window that lies over it is painted out before the picture is
// written. Wayland sessions and Windows return ErrUnsupported and omit CapabilityScreenWindowCapture.
type ScreenWindows interface {
	// Identify names the window of hint without reading any pixels. It fails when hint names no app or names
	// Nevermind (ErrConflict), and when the app has no window (ErrNotFound).
	Identify(ctx context.Context, hint ScreenWindowHint) (ScreenWindow, error)
	// CaptureWindow writes a PNG of window alone to dst, which the caller chose and removes. It returns ErrTargetGone
	// when the window no longer exists or another process owns it, and ErrDenied when the OS refuses screen capture.
	CaptureWindow(ctx context.Context, window ScreenWindow, dst string) error
}
