package manager

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/install"
)

type editPrior struct {
	files   map[string][]byte
	current map[string][]byte
}

// EditRevision is an opaque manager-issued admission token. Its contents are never sent to a model.
type EditRevision struct {
	manager    *Manager
	id         string
	generation uint64
	exists     bool
	files      map[string][]byte
}

var ErrEditConflict = errors.New("extension changed since it was read")

// CanRestoreEdit reports whether this manager session has a previous published AI edit to restore.
// RestoreEdit takes a fresh snapshot and rejects stale or manually changed source at invocation time.
func (m *Manager) CanRestoreEdit(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.editPrevious[id]
	return ok
}

// EditSnapshot captures all replaceable source files or confirms the target is absent. Unknown or
// unreadable folders are errors. A revision expires after any manager installation lifecycle change.
func (m *Manager) EditSnapshot(id string) (map[string][]byte, *EditRevision, error) {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, `/\`) {
		return nil, nil, errors.New("invalid extension folder name")
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil, nil, errors.New("extension manager is closed")
	}
	generation := m.editGeneration
	if e, err := m.findLocked(id); err == nil && (e.builtin || filepath.Base(e.bundle.Dir) != id) {
		m.mu.Unlock()
		return nil, nil, errors.New("extension is not an editable folder with this id")
	}
	m.mu.Unlock()
	files, exists, err := m.readEditTarget(id)
	if err != nil {
		return nil, nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.editGeneration != generation {
		return nil, nil, ErrEditConflict
	}
	if e, err := m.findLocked(id); err == nil && (e.builtin || filepath.Base(e.bundle.Dir) != id || !exists) {
		return nil, nil, ErrEditConflict
	}
	return cloneEditFiles(files), &EditRevision{manager: m, id: id, generation: generation, exists: exists, files: files}, nil
}

func (m *Manager) readEditTarget(id string) (map[string][]byte, bool, error) {
	_, err := m.ports.Files.Lstat(filepath.Join(m.root, id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	files, err := install.SourceSnapshot(m.ports.Files, m.root, id)
	if err != nil {
		return nil, false, err
	}
	return files, true, nil
}

// InstallEdit admits an already validated candidate only if its manager-issued revision remains current.
// Cancellation is checked immediately before publication. Once admitted, errors may follow visible effects.
// The boolean reports whether the candidate became visible, including when later steps fail.
// Manager operations are serialized; an uncooperative external writer is not locked out.
func (m *Manager) InstallEdit(ctx context.Context, id string, contents map[string][]byte, enable bool, revision *EditRevision) (published bool, err error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || revision == nil || revision.manager != m || revision.id != id || revision.generation != m.editGeneration {
		return false, ErrEditConflict
	}
	staging, _, err := install.Stage(m.ports.Files, m.ports.Clock, m.root, id, contents)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, install.Discard(m.ports.Files, staging)) }()
	// Revalidate after staging, so edits and new folders created during slow staging are not replaced.
	current, exists, err := m.readEditTarget(id)
	if err != nil {
		return false, fmt.Errorf("revalidate extension: %w", err)
	}
	if exists != revision.exists || !equalEditFiles(current, revision.files) {
		return false, ErrEditConflict
	}
	if e, err := m.findLocked(id); err == nil && (e.builtin || filepath.Base(e.bundle.Dir) != id || !exists) {
		return false, ErrEditConflict
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	m.editGeneration++
	published, err = install.PublishChecked(ctx, m.ports.Files, m.ports.Clock, m.root, id, staging, func(displaced string) error {
		snapshot, snapshotErr := install.SourceSnapshot(m.ports.Files, m.root, displaced)
		if snapshotErr != nil || !equalEditFiles(snapshot, revision.files) {
			return errors.Join(ErrEditConflict, snapshotErr)
		}
		return nil
	})
	if !published {
		return false, err
	}
	if m.editPrevious == nil {
		m.editPrevious = make(map[string]editPrior)
	}
	if revision.exists {
		m.editPrevious[id] = editPrior{files: cloneEditFiles(revision.files), current: cloneEditFiles(contents)}
	} else {
		delete(m.editPrevious, id)
	}
	return true, errors.Join(err, m.applyInstalledLocked(id, enable))
}

func cloneEditFiles(files map[string][]byte) map[string][]byte {
	if files == nil {
		return nil
	}
	copy := make(map[string][]byte, len(files))
	for name, data := range files {
		copy[name] = bytes.Clone(data)
	}
	return copy
}

func equalEditFiles(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for name, data := range a {
		other, ok := b[name]
		if !ok || !bytes.Equal(data, other) {
			return false
		}
	}
	return true
}

// RestoreEdit restores the source preceding the last published AI edit in this manager session.
// Obtain revision with EditSnapshot immediately before offering restore. A stale revision or manual
// source change rejects the restore with ErrEditConflict. The returned boolean reports publication
// even if reconciliation or cleanup fails. Like InstallEdit, external writers are not locked out.
// A successful restore retains the displaced source as the one previous revision.
func (m *Manager) RestoreEdit(ctx context.Context, id string, enable bool, revision *EditRevision) (bool, error) {
	m.mu.Lock()
	prior := m.editPrevious[id]
	previous := cloneEditFiles(prior.files)
	current := cloneEditFiles(prior.current)
	m.mu.Unlock()
	if previous == nil {
		return false, errors.New("no previous edit revision")
	}
	if revision == nil || !revision.exists || !equalEditFiles(revision.files, current) {
		return false, ErrEditConflict
	}
	return m.InstallEdit(ctx, id, previous, enable, revision)
}
