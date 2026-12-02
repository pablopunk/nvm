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

// HistoryHold pauses Nevermind's own clipboard history while a guarded read borrows the clipboard.
type HistoryHold interface {
	Hold() HistoryLease
}

// HistoryLease is one pause of the history. Own names a clipboard change count the read made or took as its own, as
// soon as the read sees it, and history never records it; Release resumes the history.
type HistoryLease interface {
	Own(count uint64)
	Release()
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
	text, late, err := r.readGuardedLocked(ctx, ports, read)
	if late == nil {
		r.mu.Unlock()
		return text, err
	}
	go r.settleLateCopy(late)
	return text, err
}

// settleLateCopy keeps the clipboard lock and the history hold while a copy that may still land is put back, then
// releases both.
func (r *Reader) settleLateCopy(late *clipboardBorrow) {
	defer r.mu.Unlock()
	defer late.lease.Release()
	_ = late.settleLateCopy()
}

// readGuardedLocked is ReadGuarded with the clipboard lock held. late is the borrow whose copy was sent but not seen
// before the read ended; the caller settles it.
func (r *Reader) readGuardedLocked(ctx context.Context, ports guardedPorts, read GuardedRead) (string, *clipboardBorrow, error) {
	if err := restoreSourceUntil(ctx, r.clock, r.focus, read.Source); err != nil {
		return "", nil, err
	}
	text, err := readGuardedAccessible(ctx, ports.selection, read.Target)
	if text != "" || err != nil {
		return text, nil, err
	}
	if err := read.stillAllowed(ctx); err != nil {
		return "", nil, err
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

// copyGuarded runs the copy fallback as one transaction with clipboard history held. A copy that was sent but not
// seen in time, or before the read was cancelled, may still land: its borrow is returned as late, with the history
// still held, for the caller to settle.
func (r *Reader) copyGuarded(ctx context.Context, ports guardedPorts, read GuardedRead) (text string, late *clipboardBorrow, err error) {
	borrow := &clipboardBorrow{ports: ports, clip: r.clip, clock: r.clock, lease: r.holdHistory()}
	defer func() {
		err = errors.Join(err, borrow.restore())
		if late == nil {
			borrow.lease.Release()
		}
	}()
	pending, err := r.snapshot()
	if err != nil {
		return "", nil, err
	}
	borrow.snapshot = pending.full
	if err := borrow.writeMarker(r.marker()); err != nil {
		return "", nil, err
	}
	if err := read.stillAllowed(ctx); err != nil {
		return "", nil, err
	}
	if err := ports.selection.CopySelectionOf(ctx, read.Target); err != nil {
		if ctx.Err() == nil {
			return "", nil, protectedFieldError(err)
		}
		return "", copyMayStillLand(borrow), err
	}
	text, err = borrow.awaitCopy(ctx)
	return text, copyMayStillLand(borrow), err
}

// copyMayStillLand is borrow when the copy it sent may land after the read stops waiting: the read ended, or nothing
// came in time, before the copy's change was seen.
func copyMayStillLand(borrow *clipboardBorrow) *clipboardBorrow {
	if !borrow.attributed || borrow.copySeen {
		return nil
	}
	return borrow
}

// holdHistory pauses clipboard history, where the engine has one to pause.
func (r *Reader) holdHistory() HistoryLease {
	if r.history == nil {
		return noHistoryLease{}
	}
	return r.history.Hold()
}

// noHistoryLease is the lease of an engine without clipboard history.
type noHistoryLease struct{}

func (noHistoryLease) Own(uint64) {}
func (noHistoryLease) Release()   {}
