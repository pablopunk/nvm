package fake

import "github.com/pablopunk/nvm/native/internal/platform"

// OpClipboardChangeCount fails ChangeCount.
const OpClipboardChangeCount = "ChangeCount"

var _ platform.ClipboardChangeCounter = (*Clipboard)(nil)

// ChangeCount is the clipboard's revision: every write moves it forward by one, as NSPasteboard's changeCount does.
func (c *Clipboard) ChangeCount() (uint64, error) {
	if err := c.faults.take(OpClipboardChangeCount); err != nil {
		return 0, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.revision, nil
}

// RestoreIfChangeCount writes snapshot back while the revision is still count.
func (c *Clipboard) RestoreIfChangeCount(snapshot platform.ClipboardSnapshot, count uint64) (uint64, bool, error) {
	want, ok := snapshot.(clipboardSnapshot)
	if !ok {
		return 0, false, platform.ErrUnsupported
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.revision != count {
		return c.revision, false, nil
	}
	c.restoreLocked(want)
	return c.revision, true, nil
}
