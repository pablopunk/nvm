package clipboard

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// changeCount reads the fake clipboard's change counter.
func changeCount(t *testing.T, clip *fake.Clipboard) uint64 {
	t.Helper()
	count, err := clip.ChangeCount()
	if err != nil {
		t.Fatal(err)
	}
	return count
}

// Finding 4: nothing is captured while a borrow holds the clipboard, and the changes it owned never are.
func TestAHeldWatcherNeverRecordsTheBorrowsOwnChanges(t *testing.T) {
	h := newHarness(t)
	release := h.watcher.Hold()
	if err := h.clip.WriteText("private selection"); err != nil {
		t.Fatal(err)
	}
	h.watcher.pollOnce(true)
	if h.history.Len() != 0 {
		t.Fatal("a held watcher recorded the borrowed clipboard")
	}

	release(changeCount(t, h.clip))
	h.watcher.pollOnce(true)

	if h.history.Len() != 0 {
		t.Fatal("the watcher recorded a change the borrow owned")
	}
}

// Finding 4: a copy of the user's during the borrow is not the borrow's: it is recorded once the hold ends.
func TestAUserCopyDuringAHoldIsRecordedAfterIt(t *testing.T) {
	h := newHarness(t)
	release := h.watcher.Hold()
	if err := h.clip.WriteText("borrowed marker"); err != nil {
		t.Fatal(err)
	}
	owned := changeCount(t, h.clip)
	if err := h.clip.WriteText("the user's copy"); err != nil {
		t.Fatal(err)
	}

	release(owned)
	h.watcher.pollOnce(true)

	if h.history.Len() != 1 {
		t.Fatalf("entries = %d; want the user's copy", h.history.Len())
	}
}

// movingClipboard changes once while the watcher reads its formats, as a copy landing mid-read does.
type movingClipboard struct {
	*fake.Clipboard
	moved bool
}

func (c *movingClipboard) Formats() ([]platform.ClipboardFormat, error) {
	formats, err := c.Clipboard.Formats()
	if !c.moved {
		c.moved = true
		_ = c.WriteText("the next copy")
	}
	return formats, err
}

// Finding 4: formats and payload come from one version; a change mid-read is read again, not mixed.
func TestTheWatcherReadsFormatsAndPayloadFromOneVersion(t *testing.T) {
	h := newHarness(t)
	if err := h.clip.WriteImagePNG(pngSolid(t, 2, 2, red)); err != nil {
		t.Fatal(err)
	}
	h.watcher.deps.Clipboard = &movingClipboard{Clipboard: h.clip}

	h.watcher.pollOnce(true)
	if h.history.Len() != 0 {
		t.Fatal("the watcher recorded a read that spanned two versions")
	}
	h.watcher.pollOnce(true)
	if entries := h.history.Len(); entries != 1 {
		t.Fatalf("entries = %d; want the next copy read on its own", entries)
	}
}
