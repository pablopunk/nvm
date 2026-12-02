package clipboard

import (
	"sync"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// Hold pauses capture while another part of Nevermind borrows the clipboard, such as the built-in AI's selection
// read. The returned release resumes it and names the clipboard change counts the borrow made or took as its own:
// those are never recorded, so neither the borrow's marker nor the text it copied reaches the history. Release runs
// once; later calls do nothing.
func (w *Watcher) Hold() (release func(owned ...uint64)) {
	w.mu.Lock()
	w.holds++
	w.mu.Unlock()
	var once sync.Once
	return func(owned ...uint64) {
		once.Do(func() { w.release(owned) })
	}
}

func (w *Watcher) release(owned []uint64) {
	w.mu.Lock()
	for _, count := range owned {
		w.ownedCounts[count] = struct{}{}
	}
	w.holds--
	w.mu.Unlock()
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// held reports whether a borrow holds the clipboard now.
func (w *Watcher) held() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.holds > 0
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
