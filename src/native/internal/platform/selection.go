package platform

import "context"

// SelectedText is the intent "send the copy gesture to the app in front, so the text it has selected lands on the
// clipboard". The port only sends the gesture: the caller gives the keyboard to the source app first and reads
// the clipboard afterwards. Capability selection.copy reports whether the OS can send it.
//
// Per-OS contract: Linux X11 sends Ctrl+C with xdotool, like the paste port, and reports ErrUnsupported on Wayland
// or without xdotool; macOS sends Command+C through System Events with osascript and needs the Accessibility
// permission (UNTESTED, see real/selected_text_darwin.go); other systems report ErrUnsupported and the capability
// is omitted. When expectedAppID is set and another app is frontmost, the port returns ErrConflict and sends nothing.
// Where the OS can tell that the focused field is a password or secure field (macOS), the port returns
// ErrProtectedTarget and sends nothing.
type SelectedText interface {
	// CopySelection sends the copy gesture to the frontmost app if it is expectedAppID, or to any app when
	// expectedAppID is "".
	CopySelection(expectedAppID string) error
}

// AccessibleSelection is the optional second way to read the selection: the OS accessibility API, which returns the
// text without a keystroke or a clipboard change. A SelectedText that also implements it is asked first; an empty
// answer (many Electron apps do not expose their selection) falls back to the copy gesture.
//
// ReadAccessibleSelection returns "" with a nil error when the focused element has no selection or does not expose
// one. It reports ErrUnsupported where the OS has no such API, ErrDenied without the permission, ErrConflict when
// the frontmost app is Nevermind itself, and ErrProtectedTarget when the focused field is a password or secure field:
// the caller then sends no copy gesture either.
type AccessibleSelection interface {
	ReadAccessibleSelection() (string, error)
}

// SelectionTarget is the app instance and window a read of the selection was approved for: the process and the
// opaque key of its focused window, as the window system names it (WindowRecord.Key).
type SelectionTarget struct {
	PID    int
	Window string
}

// GuardedSelection reads the selection of one approved target and of no other. Each operation checks, in the native
// call and immediately before it acts, that target's app is in front with target's window focused; when either
// changed it returns ErrConflict and reads or sends nothing. Capability selection.guarded-read reports it.
type GuardedSelection interface {
	// ReadSelectionOf reads target's selection through the accessibility API, as ReadAccessibleSelection does.
	ReadSelectionOf(ctx context.Context, target SelectionTarget) (string, error)
	// CopySelectionOf sends the copy gesture to target only after a positive check that its focused element exists
	// and is not a password or secure field. A secure field is ErrProtectedTarget; a focus that cannot be checked is
	// ErrUnverifiedTarget. Either way nothing is sent.
	CopySelectionOf(ctx context.Context, target SelectionTarget) error
}

// PrimarySelection is the intent "read the text the user has selected anywhere, without a keystroke and without
// touching the clipboard". Capability selection.primary reports whether the OS keeps such a selection.
//
// Per-OS contract: Linux keeps the selection in the display server's primary selection, which any app owns the moment
// the user selects text. Wayland sessions read it with wl-paste --primary (Hyprland and other wlroots compositors), X11
// sessions with xclip or xsel. The read needs no focus on the source app, so the palette being in front changes
// nothing. It is not checked against a password field: toolkits do not publish a hidden field's text as a selection.
// macOS, Windows and Linux without those tools omit the capability; macOS reads its selection through
// GuardedSelection instead.
type PrimarySelection interface {
	// ReadPrimarySelection returns the selected text, or "" with a nil error when nothing is selected. It returns
	// ErrUnsupported where the OS keeps no such selection.
	ReadPrimarySelection(ctx context.Context) (string, error)
}
