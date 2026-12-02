//go:build linux

package real

import (
	"errors"
	"os"

	"github.com/pablopunk/nvm/native/internal/platform"
	"golang.org/x/sys/unix"
)

var _ platform.NoReplaceRename = osFS{}

// RenameNoReplace moves with renameat2 and RENAME_NOREPLACE. A file system that does not support the flag answers
// EINVAL, and an old kernel ENOSYS: both refuse rather than fall back to a check and a plain rename.
func (osFS) RenameNoReplace(oldName, newName string) error {
	err := unix.Renameat2(unix.AT_FDCWD, oldName, unix.AT_FDCWD, newName, unix.RENAME_NOREPLACE)
	if errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) || errors.Is(err, unix.EOPNOTSUPP) {
		return &os.LinkError{Op: "rename", Old: oldName, New: newName, Err: platform.ErrNoReplaceUnsupported}
	}
	if err != nil {
		return &os.LinkError{Op: "rename", Old: oldName, New: newName, Err: err}
	}
	return nil
}
