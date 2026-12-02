package manager

import "fmt"

// LoadRevision names the installation of an extension the manager runs now: its source hash and its load generation.
// It changes whenever the extension is installed again, edited or reloaded, so a host that bound an approval to one
// revision can refuse to run the approved operation on another.
func (m *Manager) LoadRevision(id string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, err := m.findLocked(id)
	if err != nil || !m.isRunnable(e) {
		return "", false
	}
	return fmt.Sprintf("%s#%d", e.bundle.Hash, e.generation), true
}
