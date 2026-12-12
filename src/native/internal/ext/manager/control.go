package manager

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/bundle"
	"github.com/pablopunk/nvm/native/internal/ext/install"
	"github.com/pablopunk/nvm/native/internal/ext/sourcecheck"
	"github.com/pablopunk/nvm/native/internal/ext/supervisor"
)

// ErrUnknownExtension is returned for an id that is not on disk.
var ErrUnknownExtension = errors.New("no extension with that id is installed")

// Listing is what the extension manager shows for one folder: its declared manifest, whether it is on, what its
// runtime is doing, and why it cannot run when it cannot.
type Listing struct {
	ID       string
	Title    string
	Subtitle string
	// Icon is the icon the manifest names, or "" without one.
	Icon                string
	Dir                 string
	Enabled             bool
	Problems            []string
	Capabilities        []api.Capability
	UnknownCapabilities []api.Capability
	Runtime             supervisor.Status
	// OnlyOn says which OSes the extension is limited to, such as "macOS only", or is "" when it works everywhere.
	// It is read from the source, never from the manifest.
	OnlyOn string
	// UnsupportedHere is true when the extension cannot run on this OS. It stays enabled in the synced config, so it
	// keeps working on the OS it is for; here it is not started and contributes nothing.
	UnsupportedHere bool
}

// List returns one listing per extension folder, sorted by folder name.
func (m *Manager) List() []Listing {
	m.mu.Lock()
	defer m.mu.Unlock()
	listings := make([]Listing, 0, len(m.entries))
	for _, key := range m.sortedKeysLocked() {
		if e := m.entries[key]; !e.builtin {
			listings = append(listings, m.listingLocked(key, e))
		}
	}
	return listings
}

func (m *Manager) listingLocked(key string, e *entry) Listing {
	manifest := e.bundle.Manifest
	listing := Listing{
		ID:                  manifest.ID,
		Title:               manifest.Title,
		Subtitle:            manifest.Subtitle,
		Icon:                manifest.Icon,
		Dir:                 e.bundle.Dir,
		Enabled:             m.isEnabled(manifest),
		Problems:            e.bundle.Problems,
		Capabilities:        manifest.Capabilities,
		UnknownCapabilities: manifest.UnknownCapabilities(),
		OnlyOn:              e.platforms.Label(),
		UnsupportedHere:     !m.supportedHere(e),
	}
	if e.runtime != nil {
		listing.Runtime = e.runtime.Status()
	}
	if listing.ID == "" {
		listing.ID = key
	}
	return listing
}

// Source returns the source text of an installed extension, for the source view.
func (m *Manager) Source(id string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, err := m.findLocked(id)
	if err != nil {
		return "", err
	}
	if e.builtin {
		return "", ErrBuiltIn
	}
	return string(e.bundle.Source), nil
}

// Definition returns the manifest and source of an installed extension: the version an AI chat edits.
func (m *Manager) Definition(id string) (api.Manifest, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, err := m.findLocked(id)
	if err != nil {
		return api.Manifest{}, "", err
	}
	return e.bundle.Manifest, string(e.bundle.Source), nil
}

// Icon is the icon an installed extension's manifest names, or "" when it names none or is not installed.
func (m *Manager) Icon(id string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, err := m.findLocked(id); err == nil {
		return e.bundle.Manifest.Icon
	}
	return ""
}

// Title is the title an installed extension's manifest names, or its id when it names none or is not installed.
func (m *Manager) Title(id string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e, err := m.findLocked(id); err == nil && e.bundle.Manifest.Title != "" {
		return e.bundle.Manifest.Title
	}
	return id
}

// Enable turns an extension on and starts it. A disabled-by-failure extension is reset first.
func (m *Manager) Enable(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.editGeneration++
	e, err := m.findLocked(id)
	if err != nil {
		return err
	}
	if e.builtin {
		return ErrBuiltIn
	}
	wasEnabled := m.isEnabled(e.bundle.Manifest)
	if err := m.enabled.SetEnabled(id, true, reviewedCapabilities(e.bundle.Manifest)); err != nil {
		return fmt.Errorf("save enabled state: %w", err)
	}
	if e.runtime == nil {
		return fmt.Errorf("extension %s does not load: %s", id, joinProblems(e.bundle.Problems))
	}
	if !wasEnabled {
		m.replaceLocked(filepath.Base(e.bundle.Dir), e.bundle)
		return nil
	}
	if m.supportedHere(e) {
		e.runtime.Reset()
		e.runtime.Start()
	}
	return nil
}

// Disable turns an extension off and stops its child process.
func (m *Manager) Disable(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.editGeneration++
	e, err := m.findLocked(id)
	if err != nil {
		return err
	}
	if e.builtin {
		return ErrBuiltIn
	}
	if err := m.enabled.SetEnabled(id, false, nil); err != nil {
		return fmt.Errorf("save enabled state: %w", err)
	}
	e.snapshotIdentity = nil
	e.enabledApplied = false
	m.commands.forget(id)
	stopEntry(e)
	return nil
}

// Install writes an extension folder atomically and reloads it. The enabled state is set to enable, so a new
// version of an enabled extension is off until its owner reviews it again: dropped-in files default to off.
func (m *Manager) Install(id string, contents map[string][]byte, enable bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.editGeneration++
	if err := install.Install(m.ports.Files, m.ports.Clock, m.root, id, contents); err != nil {
		return err
	}
	delete(m.editPrevious, id)
	return m.applyInstalledLocked(id, enable)
}

// Check runs the candidate files the way a child would load them, without publishing anything. It returns the
// protocol methods the source implements, or why it does not load, including the Yaegi compile errors. A source
// that calls a service its manifest does not declare is refused before it loads, since the host would refuse
// that call at run time. The staging folder is removed on every path.
func (m *Manager) Check(id string, contents map[string][]byte) ([]string, error) {
	if size := candidateBytes(contents); size > maxCheckedBytes {
		return nil, fmt.Errorf("the extension files total %d bytes; keep them under %d bytes", size, maxCheckedBytes)
	}
	staging, staged, err := install.Stage(m.ports.Files, m.ports.Clock, m.root, id, contents)
	if err != nil {
		return nil, err
	}
	defer func() { _ = install.Discard(m.ports.Files, staging) }()
	if missing := sourcecheck.UndeclaredUses(staged.Manifest, contents); len(missing) > 0 {
		return nil, errors.New(sourcecheck.Explain(missing))
	}
	if unknown := sourcecheck.UnknownMenuBarIcons(contents); len(unknown) > 0 {
		return nil, errors.New(sourcecheck.ExplainUnknownIcons(unknown))
	}
	identity := api.Identity{ID: id, Title: staged.Manifest.Title}
	return supervisor.ProbeSource(m.config, identity, filepath.Join(staging, bundle.SourceFile))
}

// maxCheckedBytes bounds the files Check loads in the interpreter, so a candidate cannot use a large amount of memory
// while it compiles.
const maxCheckedBytes = 1 << 20

func candidateBytes(contents map[string][]byte) int {
	total := 0
	for _, data := range contents {
		total += len(data)
	}
	return total
}

// Uninstall stops the extension, removes its folder and forgets its enabled state.
func (m *Manager) Uninstall(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.editGeneration++
	e, err := m.findLocked(id)
	if err != nil {
		return err
	}
	if e.builtin {
		return ErrBuiltIn
	}
	m.commands.forget(id)
	stopEntry(e)
	if err := install.Uninstall(m.ports.Files, m.ports.Clock, m.root, filepath.Base(e.bundle.Dir)); err != nil {
		return err
	}
	delete(m.editPrevious, id)
	if err := m.enabled.SetEnabled(id, false, nil); err != nil {
		return fmt.Errorf("save enabled state: %w", err)
	}
	return m.reloadLocked()
}

// applyInstalledLocked records the enabled choice for a folder just written, pinned to the capabilities its new
// manifest declares, and applies the rescanned folder.
func (m *Manager) applyInstalledLocked(id string, enable bool) error {
	bundles, err := bundle.Scan(m.ports.Files, m.root)
	if err != nil {
		return err
	}
	var capabilities []string
	for _, b := range bundles {
		if b.Manifest.ID == id {
			capabilities = reviewedCapabilities(b.Manifest)
		}
	}
	if err := m.enabled.SetEnabled(id, enable, capabilities); err != nil {
		return fmt.Errorf("save enabled state: %w", err)
	}
	m.refreshLocked(bundles)
	return nil
}

// reloadLocked rescans the folder and applies it. A scan error changes nothing, so a failed read never looks
// like an uninstall of every extension.
func (m *Manager) reloadLocked() error {
	bundles, err := bundle.Scan(m.ports.Files, m.root)
	if err != nil {
		return err
	}
	m.refreshLocked(bundles)
	return nil
}

// findLocked returns the entry whose manifest id, or folder name, is id.
func (m *Manager) findLocked(id string) (*entry, error) {
	if e, ok := m.entries[id]; ok {
		return e, nil
	}
	for _, e := range m.entries {
		if e.bundle.Manifest.ID == id {
			return e, nil
		}
	}
	return nil, ErrUnknownExtension
}

func joinProblems(problems []string) string {
	return strings.Join(problems, "; ")
}
