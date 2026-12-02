//go:build windows

package real

import (
	"os"

	"github.com/pablopunk/nvm/native/internal/platform"
	"golang.org/x/sys/windows"
)

var _ platform.NoReplaceRename = osFS{}

// RenameNoReplace moves with MoveFileEx without MOVEFILE_REPLACE_EXISTING, which fails on a taken name, and without
// MOVEFILE_COPY_ALLOWED, so it never copies across volumes.
func (osFS) RenameNoReplace(oldName, newName string) error {
	from, err := windows.UTF16PtrFromString(oldName)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(newName)
	if err != nil {
		return err
	}
	if err := windows.MoveFileEx(from, to, 0); err != nil {
		return &os.LinkError{Op: "rename", Old: oldName, New: newName, Err: err}
	}
	return nil
}
