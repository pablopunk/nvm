// Package audiomute temporarily mutes the recording's audio outputs and journals their original states.
package audiomute

import (
	"errors"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// Journal holds the original mute state of each output still awaiting restoration.
type Journal interface {
	Save(map[string]bool) error
	Load() (map[string]bool, error)
}

// Muter mutes outputs through the platform port. The owner serializes its calls and owns one lease at a time.
type Muter struct {
	output  platform.OutputMuter
	journal Journal
}

func New(output platform.OutputMuter, journal Journal) *Muter {
	return &Muter{output: output, journal: journal}
}

// Lease holds all the outputs muted during one capture.
type Lease struct {
	muter         *Muter
	targets       map[string]bool
	tracksDefault bool
}

func (l *Lease) TracksDefault() bool {
	return l != nil && l.tracksDefault
}

// Begin retries pending restorations before snapshotting the current output. An unavailable output can remain in
// the journal while dictation mutes a different one. A lease may be returned alongside a recovery warning.
func (m *Muter) Begin() (*Lease, error) {
	recoveryErr := m.RecoverAfterCrash()
	state, err := m.output.MuteState()
	if errors.Is(err, platform.ErrUnsupported) {
		return nil, recoveryErr
	}
	if err != nil {
		return nil, errors.Join(recoveryErr, err)
	}
	lease := &Lease{muter: m, targets: make(map[string]bool), tracksDefault: state.Target != ""}
	if err := lease.mute(state); err != nil {
		return nil, errors.Join(recoveryErr, err)
	}
	return lease, recoveryErr
}

// Refresh mutes a new default when the audio route changes mid-capture.
func (l *Lease) Refresh() error {
	state, err := l.muter.output.MuteState()
	if err != nil {
		return err
	}
	return l.mute(state)
}

func (l *Lease) mute(state platform.OutputMuteState) error {
	m := l.muter
	if _, active := l.targets[state.Target]; active {
		if state.WasMuted {
			return nil
		}
		return m.output.SetMuted(state.Target, true)
	}
	pending, err := m.journal.Load()
	if err != nil {
		return err
	}
	wasMuted, exists := pending[state.Target]
	if !exists {
		wasMuted = state.WasMuted
		if pending == nil {
			pending = make(map[string]bool)
		}
		pending[state.Target] = wasMuted
		if err := m.journal.Save(pending); err != nil {
			return err
		}
	}
	if err := m.output.SetMuted(state.Target, true); err != nil {
		// A command can fail after changing the output. Keep the entry if rollback fails too.
		return errors.Join(err, m.restore(pending, map[string]bool{state.Target: wasMuted}))
	}
	l.targets[state.Target] = wasMuted
	return nil
}

// Restore gives back the outputs changed by this lease. Failed restorations remain in the journal.
func (l *Lease) Restore() error {
	if l == nil || len(l.targets) == 0 {
		return nil
	}
	pending, err := l.muter.journal.Load()
	if err != nil {
		return err
	}
	err = l.muter.restore(pending, l.targets)
	clear(l.targets)
	return err
}

// RecoverAfterCrash retries saved restorations outside a live lease.
func (m *Muter) RecoverAfterCrash() error {
	pending, err := m.journal.Load()
	if err != nil {
		return err
	}
	return m.restore(pending, pending)
}

func (m *Muter) restore(pending, targets map[string]bool) error {
	var failures []error
	changed := false
	for target, wasMuted := range targets {
		if err := m.output.SetMuted(target, wasMuted); err != nil {
			failures = append(failures, fmt.Errorf("restore mute for %q: %w", target, err))
			continue
		}
		delete(pending, target)
		changed = true
	}
	if changed {
		failures = append(failures, m.journal.Save(pending))
	}
	return errors.Join(failures...)
}
