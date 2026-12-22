package settings

import (
	"fmt"
	"sync"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// LaunchAtLogin is the sign-in start of the app. It belongs to the user, never the system, and is offered only when
// the OS supports the autostart capability. It remembers the last state it read, because the OS can take hundreds of
// milliseconds to answer and the settings page draws the state on every search. A nil LaunchAtLogin is unsupported.
type LaunchAtLogin struct {
	port      platform.Autostart
	supported bool

	mu    sync.Mutex
	known bool
	on    bool
	// changes counts the states Set stored, so a reading that began before one never replaces it.
	changes int
}

// NewLaunchAtLogin wraps the Autostart port. supported is the autostart capability of the system.
func NewLaunchAtLogin(port platform.Autostart, supported bool) *LaunchAtLogin {
	return &LaunchAtLogin{port: port, supported: supported}
}

// Supported reports whether the settings should offer the toggle at all.
func (l *LaunchAtLogin) Supported() bool {
	return l != nil && l.supported && l.port != nil
}

// Enabled reports whether the app starts at sign-in, as last read. It asks the OS only when nothing was read yet.
func (l *LaunchAtLogin) Enabled() bool {
	if !l.Supported() {
		return false
	}
	l.mu.Lock()
	known, on := l.known, l.on
	l.mu.Unlock()
	if !known {
		l.Refresh()
		l.mu.Lock()
		on = l.on
		l.mu.Unlock()
	}
	return on
}

// Refresh reads the state from the OS, which the user can also change in the system settings, and reports whether it
// differs from the one Enabled answered before. An unreadable state reads as off, never as on. Call it off the UI
// thread. The lock is never held while the OS answers, since a platform may answer on the UI thread.
func (l *LaunchAtLogin) Refresh() (changed bool) {
	if !l.Supported() {
		return false
	}
	l.mu.Lock()
	changes := l.changes
	l.mu.Unlock()
	on, err := l.port.Enabled()
	on = on && err == nil
	l.mu.Lock()
	defer l.mu.Unlock()
	if changes != l.changes {
		return false
	}
	changed = l.known && l.on != on
	l.known, l.on = true, on
	return changed
}

func (l *LaunchAtLogin) remember(on bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.known, l.on = true, on
	l.changes++
}

// Set turns the sign-in start on or off. It returns the sentence the palette shows: what happened, or why not.
func (l *LaunchAtLogin) Set(on bool) (string, error) {
	if !l.Supported() {
		return "Start at login is not available on this system", platform.ErrUnsupported
	}
	if err := l.port.Set(on); err != nil {
		return fmt.Sprintf("Could not %s start at login", verb(on)), err
	}
	l.remember(on)
	if on {
		return "Nevermind will start at login", nil
	}
	return "Nevermind will not start at login", nil
}

// verb is the infinitive of the change, for the failure sentence.
func verb(on bool) string {
	if on {
		return "enable"
	}
	return "disable"
}
