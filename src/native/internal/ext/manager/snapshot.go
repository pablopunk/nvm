package manager

import (
	"errors"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/logx"
)

// SnapshotIdentity scopes an in-memory presentation snapshot to an enabled installation.
// The opaque identity is replaced on disable or installation replacement.
func (m *Manager) SnapshotIdentity(id string) any {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, err := m.findLocked(id)
	if err != nil || e.builtin || e.runtime == nil || !m.isRunnable(e) {
		return nil
	}
	return snapshotIdentityLocked(e)
}

// InstallationRevision is the revision of the files of the enabled installation identity names, the snapshot identity
// a view of it was drawn under. It reports false when that installation was disabled, replaced or removed since.
func (m *Manager) InstallationRevision(id string, identity any) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, err := m.findLocked(id)
	if err != nil || e.builtin || e.runtime == nil || !m.isRunnable(e) || identity == nil || identity != e.snapshotIdentity {
		return "", false
	}
	return e.bundle.Hash, true
}

// snapshotIdentityLocked returns the identity of the originating installation. Caller holds the manager lock.
func snapshotIdentityLocked(e *entry) any {
	if e.builtin {
		return nil
	}
	if e.snapshotIdentity == nil {
		e.snapshotIdentity = new(byte)
	}
	return e.snapshotIdentity
}

// MayCopyImage authorizes an action against the same enabled installation that created the view.
// Clipboard History retains access to its own stored pictures without granting arbitrary file access.
func (m *Manager) MayCopyImage(id string, identity any, clipboardPicture bool) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, err := m.findLocked(id)
	if err != nil || !m.isRunnable(e) {
		return false
	}
	if e.builtin && id == "nevermind.clipboard" && clipboardPicture {
		return true
	}
	if !e.builtin && (e.runtime == nil || identity == nil || identity != e.snapshotIdentity) {
		return false
	}
	for _, capability := range e.bundle.Manifest.Capabilities {
		if capability == api.CapabilityDesktopFiles {
			return true
		}
	}
	return false
}

// rescanAfterSourceChange scans the folder again after a child refused files that changed since the last scan, so the
// changed version loads as a new installation with services of its own revision, and none of the old one's grants.
func (m *Manager) rescanAfterSourceChange() {
	if err := m.Refresh(); err != nil {
		logs := m.ports.Logs
		if logs == nil {
			logs = logx.Default()
		}
		logs.Warn("rescan after a source change failed", logx.F{"error": err.Error()})
	}
}

// errInstallationReplaced refuses a view's action once its installation no longer answers for the extension. The palette
// shows the text as it is.
//
//lint:ignore ST1005 user-facing copy, shown as written
var errInstallationReplaced = errors.New("This action expired; reopen the view")

// admitInstallation admits only the installation identity names, and nil when identity is nil. A built-in is never
// replaced while the app runs, so it is always admitted. The check runs under the manager lock as the runtime is chosen.
func admitInstallation(identity any) func(*entry) error {
	if identity == nil {
		return nil
	}
	return func(e *entry) error {
		if e.builtin || identity == snapshotIdentityLocked(e) {
			return nil
		}
		return errInstallationReplaced
	}
}
