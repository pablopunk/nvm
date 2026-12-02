//go:build darwin

package real

import (
	"errors"
	"os"

	"github.com/pablopunk/nvm/native/internal/platform"
	"golang.org/x/sys/unix"
)

var _ platform.NoReplaceRename = osFS{}

// RenameNoReplace moves with renamex_np and RENAME_EXCL. A volume that does not support the flag answers ENOTSUP or
// EINVAL, and the move is refused rather than made with a check and a plain rename.
func (osFS) RenameNoReplace(oldName, newName string) error {
	err := unix.RenamexNp(oldName, newName, unix.RENAME_EXCL)
	if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) {
		return &os.LinkError{Op: "rename", Old: oldName, New: newName, Err: platform.ErrNoReplaceUnsupported}
	}
	if err != nil {
		return &os.LinkError{Op: "rename", Old: oldName, New: newName, Err: err}
	}
	return nil
}
