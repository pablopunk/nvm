package manager

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/sourcecheck"
)

// CatalogEntry is one installed folder extension as the extension builder sees it: its identity, whether it is on, and
// the command and root row titles its source declares, and its declared capabilities. The titles are read from the source, so a disabled extension
// is listed with the same titles as a running one.
type CatalogEntry struct {
	ID           string
	Title        string
	Subtitle     string
	Enabled      bool
	Titles       []string
	Capabilities []string
}

// Catalog returns one entry per folder extension, sorted by folder name. Built-in extensions are not listed.
func (m *Manager) Catalog() []CatalogEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	entries := make([]CatalogEntry, 0, len(m.entries))
	for _, key := range m.sortedKeysLocked() {
		e := m.entries[key]
		if e.builtin {
			continue
		}
		manifest := e.bundle.Manifest
		entries = append(entries, CatalogEntry{
			ID:           manifest.ID,
			Title:        manifest.Title,
			Subtitle:     manifest.Subtitle,
			Enabled:      m.isEnabled(manifest),
			Titles:       sourcecheck.DisplayTitles(map[string][]byte{"main.go": e.bundle.Source}),
			Capabilities: capabilityNames(manifest.Capabilities),
		})
	}
	return entries
}

// capabilityNames lists an extension's declared capabilities by name, such as "shell" and "network".
func capabilityNames(capabilities []api.Capability) []string {
	names := make([]string, len(capabilities))
	for i, capability := range capabilities {
		names[i] = string(capability)
	}
	return names
}
