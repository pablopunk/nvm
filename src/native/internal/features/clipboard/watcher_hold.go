package clipboard

import (
	"sync"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// HoldLease is one borrow's pause of the history. Own names a clipboard change count the borrow made or took as its
// own the moment it sees it: that change is never recorded, even by a read that started before the borrow. Release
// resumes capture; it runs once and later calls do nothing.
type HoldLease struct {
	w    *Watcher
	once sync.Once
}

// Hold pauses capture while another part of Nevermind borrows the clipboard, such as the built-in AI's selection
// read. Neither the borrow's marker nor the text it copied reaches the history.
func (w *Watcher) Hold() *HoldLease {
	w.mu.Lock()
	w.holds++
	w.holdGeneration++
	w.mu.Unlock()
	return &HoldLease{w: w}
}

// Own records count as a change the borrow owns.
func (l *HoldLease) Own(count uint64) {
	l.w.mu.Lock()
	defer l.w.mu.Unlock()
	l.w.ownedCounts[count] = struct{}{}
}

// Release resumes capture.
func (l *HoldLease) Release() {
	l.once.Do(l.w.release)
}

func (w *Watcher) release() {
	w.mu.Lock()
	w.holds--
	w.holdGeneration++
	w.mu.Unlock()
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// unheldGeneration reports whether no borrow holds the clipboard now, and the hold generation a later save checks.
func (w *Watcher) unheldGeneration() (uint64, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.holdGeneration, w.holds == 0
}

// mayStillSave reports whether a read that began at generation may be saved: no borrow started or ended since, and
// its change is not one a borrow owns. A borrow that began mid-read may have put its own text on the clipboard.
func (w *Watcher) mayStillSave(generation, version uint64, versioned bool) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.holds > 0 || w.holdGeneration != generation {
		return false
	}
	_, owned := w.ownedCounts[version]
	return !versioned || !owned
}

// changeCount is the clipboard's change counter, where it has one Nevermind can read.
func (w *Watcher) changeCount() (uint64, bool) {
	counter, ok := w.deps.Clipboard.(platform.ClipboardChangeCounter)
	if !ok {
		return 0, false
	}
	count, err := counter.ChangeCount()
	return count, err == nil
}

// isOwnedChange reports whether count is a change a borrow named as its own, and forgets the owned changes older than
// count, which the counter has passed for good.
func (w *Watcher) isOwnedChange(count uint64) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	for owned := range w.ownedCounts {
		if owned < count {
			delete(w.ownedCounts, owned)
		}
	}
	_, owned := w.ownedCounts[count]
	return owned
}

// sameChange reports whether the clipboard still shows the change count read before its content, so the formats and
// the payload of a capture come from one version. A clipboard without a counter always does.
func (w *Watcher) sameChange(before uint64, versioned bool) bool {
	if !versioned {
		return true
	}
	after, ok := w.changeCount()
	return ok && after == before
}
