package desktop

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// None is the integration of a session no adapter knows: the system binds the shortcuts and nothing else happens.
type None struct{}

var _ Integration = None{}

// Name is empty: there is nothing to name.
func (None) Name() string { return "" }

// Active is false.
func (None) Active() bool { return false }

// Hotkeys is the system's own port.
func (None) Hotkeys(system platform.Hotkeys, _ func()) platform.Hotkeys { return system }

// Sync does nothing.
func (None) Sync(context.Context, Desired) (Outcome, error) { return Outcome{}, nil }

// UserBindRunsAction is false: the config of an unknown desktop is not read.
func (None) UserBindRunsAction(context.Context, string) bool { return false }

// Commands is empty.
func (None) Commands() []Command { return nil }
