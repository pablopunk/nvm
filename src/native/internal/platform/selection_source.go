package platform

import (
	"context"
	"errors"
)

// SelectionSource names the app instance and window a summon opened over. It never holds any text.
type SelectionSource struct {
	AppName string
	// AppID is the app's stable identity, the bundle ID on macOS.
	AppID string
	PID   int
	// LaunchedAt tells this run of the app from a later one that reuses its PID.
	LaunchedAt  string
	WindowTitle string
}

// DisplayName is the app's name for questions and messages, falling back to its identity.
func (s SelectionSource) DisplayName() string {
	if s.AppName != "" {
		return s.AppName
	}
	if s.AppID != "" {
		return s.AppID
	}
	return "the app in front"
}

// HeldSelection is the focused text element recorded at summon. The OS keeps a reference to that element, so a later
// read reaches it and no other, whatever has the keyboard by then.
type HeldSelection interface {
	Source() SelectionSource
	// ReadSelectedText returns the text selected in the held element, or "" when nothing is selected. It classifies the
	// element before and after the read and returns ErrProtectedTarget for a password or secure field, one it cannot
	// classify or an accessibility error, ErrDenied when access is refused, and ErrTargetGone once the app instance or
	// the element no longer exists or the hold was released.
	ReadSelectedText(ctx context.Context) (string, error)
	// Release lets the element go without waiting for a read in flight or the OS helper. It closes admission before it
	// returns: no read starts reaching the element afterwards, and later reads return ErrTargetGone.
	Release()
}

// SelectionSources is the intent "record the text field the palette opens over, so its selection can be read later
// without a keystroke and without reading anything now".
//
// Per-OS contract: macOS holds the focused accessibility element of the app named at summon in a helper process, with
// the app's PID and launch date and the title of the element's own window. It refuses another app in front, an
// element it cannot classify, any accessibility error and a secure field, at capture and before and after every read.
// Other systems return ErrUnsupported and omit CapabilitySelectionTargetedRead: X11 cannot tie its PRIMARY selection
// to the recorded window reliably, since toolkits own it through hidden windows.
type SelectionSources interface {
	// HoldFocused records the focused element of expected, the app the caller found in front at the summon. It fails,
	// and holds nothing, when expected is empty or is Nevermind, when another app is in front by then (ErrConflict),
	// when no element has focus, when the element is protected or unclassifiable (ErrProtectedTarget) or when access
	// is refused (ErrDenied).
	HoldFocused(ctx context.Context, expected WindowApp) (HeldSelection, error)
}

// ErrProtectedTarget is returned for a password or secure field, or a field the OS cannot classify, whose selection
// must not be read.
var ErrProtectedTarget = errors.New("platform: the focused field is protected or cannot be classified")

// ErrTargetGone is returned when a held app instance or element no longer exists, or its hold was released.
var ErrTargetGone = errors.New("platform: the held target is gone")
