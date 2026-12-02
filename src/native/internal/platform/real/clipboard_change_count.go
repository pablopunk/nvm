package real

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/pablopunk/nvm/native/internal/platform"
)

var _ platform.ClipboardChangeCounter = (*clipboard)(nil)

// ChangeCount is the system clipboard's change counter, or ErrUnsupported where Nevermind cannot read one.
func (c *clipboard) ChangeCount() (uint64, error) {
	count, ok := pasteboardChangeCount()
	if !ok {
		return 0, platform.ErrUnsupported
	}
	return count, nil
}

// RestoreIfChangeCount checks the counter and writes snapshot in one main-thread operation, so no write of Nevermind's
// own lands between them.
func (c *clipboard) RestoreIfChangeCount(snapshot platform.ClipboardSnapshot, count uint64) (uint64, bool, error) {
	data, ok := snapshot.(transfer.Data)
	if !ok {
		return 0, false, platform.ErrUnsupported
	}
	var (
		after      uint64
		restored   bool
		restoreErr error
	)
	mygo.RunOnMain(func() {
		current, err := c.ChangeCount()
		if err != nil || current != count {
			after, restoreErr = current, err
			return
		}
		if restoreErr = mygo.Clipboard.Write(data); restoreErr == nil {
			restored = true
			after, restoreErr = c.ChangeCount()
		}
	})
	return after, restored, restoreErr
}
