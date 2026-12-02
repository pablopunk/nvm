package selection

import (
	"context"
	"errors"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// GuardedRead is one read of the selection the user approved: Source is the window the keyboard goes back to where
// the OS has a focus port, Target the app and window the native read and copy check immediately before they act, and
// StillCurrent reports whether the approval still holds. It is asked again right before the copy is sent.
type GuardedRead struct {
	Source       platform.FocusTarget
	Target       platform.SelectionTarget
	StillCurrent func() error
}

// stillAllowed returns why the read must stop now: ctx ended or the approval no longer holds.
func (read GuardedRead) stillAllowed(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if read.StillCurrent != nil {
		return read.StillCurrent()
	}
	return nil
}

// HistoryHold pauses Nevermind's own clipboard history while a guarded read borrows the clipboard. release resumes
// it and names the clipboard change counts the read made or took as its own, which history never records.
type HistoryHold interface {
	Hold() (release func(owned ...uint64))
}

// guardedPorts are the ports a guarded read needs: a selection that checks its target natively, and a clipboard with
// full snapshots and a change counter, so every change can be attributed.
type guardedPorts struct {
	selection platform.GuardedSelection
	clip      platform.ClipboardSnapshotter
	counter   platform.ClipboardChangeCounter
}

// SupportsGuardedRead reports whether selection and clip offer everything a guarded read needs.
func SupportsGuardedRead(selection platform.SelectedText, clip platform.Clipboard) bool {
	_, err := guardedPortsOf(selection, clip)
	return err == nil
}

func guardedPortsOf(selection platform.SelectedText, clip platform.Clipboard) (guardedPorts, error) {
	guarded, okSelection := selection.(platform.GuardedSelection)
	snapshotter, okSnapshot := clip.(platform.ClipboardSnapshotter)
	counter, okCounter := clip.(platform.ClipboardChangeCounter)
	if !okSelection || !okSnapshot || !okCounter {
		return guardedPorts{}, platform.ErrUnsupported
	}
	return guardedPorts{selection: guarded, clip: snapshotter, counter: counter}, nil
}

// ReadGuarded reads the text selected in read.Target and in no other app or window. Accessibility answers first; an
// app that does not expose its selection is read through the copy gesture, sent only after a positive check that the
// focused field is not a password field, and only while ctx lasts and read still holds. Clipboard history is paused
// for the whole borrow. The copy's result is taken only when it is the one clipboard change after the marker and holds
// text; any other change is refused, and the clipboard is put back only while it still shows the read's own change.
func (r *Reader) ReadGuarded(ctx context.Context, read GuardedRead) (string, error) {
	ports, err := guardedPortsOf(r.selection, r.clip)
	if err != nil {
		return "", err
	}
	if err := r.mu.LockUntil(ctx); err != nil {
		return "", err
	}
	defer r.mu.Unlock()
	if err := restoreSourceUntil(ctx, r.clock, r.focus, read.Source); err != nil {
		return "", err
	}
	text, err := readGuardedAccessible(ctx, ports.selection, read.Target)
	if text != "" || err != nil {
		return text, err
	}
	if err := read.stillAllowed(ctx); err != nil {
		return "", err
	}
	return r.copyGuarded(ctx, ports, read)
}

// readGuardedAccessible asks Accessibility for target's selection. A changed target, a password field and an ended
// read stop the whole read; any other failure is an empty answer, and the copy gesture reports what is still wrong.
func readGuardedAccessible(ctx context.Context, selection platform.GuardedSelection, target platform.SelectionTarget) (string, error) {
	text, err := selection.ReadSelectionOf(ctx, target)
	switch {
	case err == nil:
		return text, nil
	case errors.Is(err, platform.ErrProtectedTarget):
		return "", ErrProtectedField
	case errors.Is(err, platform.ErrConflict), errors.Is(err, platform.ErrUnverifiedTarget), ctx.Err() != nil:
		return "", err
	}
	return "", nil
}

// copyGuarded runs the copy fallback as one transaction with clipboard history held.
func (r *Reader) copyGuarded(ctx context.Context, ports guardedPorts, read GuardedRead) (text string, err error) {
	release := r.holdHistory()
	borrow := &clipboardBorrow{ports: ports, clip: r.clip, clock: r.clock}
	defer func() { release(borrow.owned...) }()
	pending, err := r.snapshot()
	if err != nil {
		return "", err
	}
	borrow.snapshot = pending.full
	defer func() { err = errors.Join(err, borrow.restore()) }()
	if err := borrow.writeMarker(r.marker()); err != nil {
		return "", err
	}
	if err := read.stillAllowed(ctx); err != nil {
		return "", err
	}
	if err := ports.selection.CopySelectionOf(ctx, read.Target); err != nil {
		return "", protectedFieldError(err)
	}
	return borrow.awaitCopy(ctx)
}

// holdHistory pauses clipboard history, where the engine has one to pause.
func (r *Reader) holdHistory() func(owned ...uint64) {
	if r.history == nil {
		return func(...uint64) {}
	}
	return r.history.Hold()
}
