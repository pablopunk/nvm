package platform

import "context"

// SelectionSource names where a selection lives: the app, its window and the focused control, as the OS identifies
// them. It never holds any text. Control is an opaque identity of the focused text control, or "" where the OS cannot
// name one; the window, or the app alone, is then the narrowest target the host can check.
type SelectionSource struct {
	AppName string
	// AppID is the app's stable identity: a bundle ID on macOS, the window class on X11.
	AppID   string
	PID     int
	Window  string
	Control string
}

// Known reports whether the source names any app.
func (s SelectionSource) Known() bool { return s.PID != 0 || s.AppID != "" }

// ControlKnown reports whether the OS named the focused control, not only the app or its window.
func (s SelectionSource) ControlKnown() bool { return s.Control != "" }

// SameTarget reports whether other is the same app, window and control as s, comparing only what s recorded.
func (s SelectionSource) SameTarget(other SelectionSource) bool {
	if !s.Known() || s.PID != other.PID || s.AppID != other.AppID {
		return false
	}
	if s.Window != "" && s.Window != other.Window {
		return false
	}
	return s.Control == "" || s.Control == other.Control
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

// SelectionSources is the intent "name the app, window and text field that has the keyboard, without reading
// anything in it". The palette records one at summon and checks it again before the selection is read or replaced.
//
// Per-OS contract: Linux X11 names the window and its process with xdotool and the app by its window class with
// xprop; X11 has no focused-control identity, so Control stays "". macOS names the frontmost app through Launch
// Services and the focused accessibility element through the helper; Control stays "" without the Accessibility
// permission. Other systems report ErrUnsupported.
type SelectionSources interface {
	// Identify names the source of the summon. captured is the window the palette recorded before it took the
	// keyboard, or the zero target where the OS has no focus port; the OS fills in what it can add to it.
	Identify(ctx context.Context, captured FocusTarget) (SelectionSource, error)
	// Current names what has the keyboard now. It returns ErrNotFound when nothing does and ErrConflict when it is
	// Nevermind's palette.
	Current(ctx context.Context) (SelectionSource, error)
}

// AccessibleReplacement is the optional way to replace a selection through the OS accessibility API, without a
// keystroke or a clipboard change. A SelectedText that implements it is asked first where the palette keeps the
// keyboard while it replaces. It returns true only once the target's text reflects the change, as the OS contract
// for selected-text writes requires.
type AccessibleReplacement interface {
	ReplaceAccessibleSelection(text string) (bool, error)
}
