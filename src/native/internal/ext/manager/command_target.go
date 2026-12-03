package manager

import (
	"context"
	"errors"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/grants"
)

// ErrStaleCommandTarget refuses a host-run command whose extension was replaced since the host read its commands, or
// no longer declares a capability the run needs. The host reads the commands again before it runs them.
var ErrStaleCommandTarget = errors.New("the extension changed since its commands were read")

// CommandTarget is the installation that declared a command the host runs on its own, such as from a trigger, and
// what the run needs from it.
type CommandTarget struct {
	ExtensionID string
	// Origin is the installation identity of the command answer the run was planned from (CommandResult.Origin).
	Origin any
	// Requires are capabilities the installation must still declare, such as desktop.apps for a run that carries
	// the apps the user started.
	Requires []api.Capability
}

// RunCommandFor runs a host-selected command on the installation target names. A replacement installation, or one that
// dropped a required capability, is refused with ErrStaleCommandTarget, checked under the manager lock as the runtime
// is chosen, so data meant for the old installation never reaches the new one.
func (m *Manager) RunCommandFor(ctx context.Context, target CommandTarget, invocation api.Invocation) (api.Result, *api.Failure, error) {
	return m.runOn(ctx, target.ExtensionID, invocation, true, target.admitsLocked)
}

// admitsLocked reports whether e is still the installation target was planned from and still declares what it
// requires. The caller holds the manager lock.
func (target CommandTarget) admitsLocked(e *entry) error {
	if snapshotIdentityLocked(e) != target.Origin {
		return ErrStaleCommandTarget
	}
	granted := grants.Granted(e.bundle.Manifest.Capabilities)
	for _, capability := range target.Requires {
		if !granted[capability] {
			return ErrStaleCommandTarget
		}
	}
	return nil
}
