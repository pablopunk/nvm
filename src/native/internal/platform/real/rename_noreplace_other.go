//go:build !linux && !darwin && !windows

package real

import (
	"os"

	"github.com/pablopunk/nvm/native/internal/platform"
)

var _ platform.NoReplaceRename = osFS{}

// RenameNoReplace refuses where the system has no atomic no-replace rename.
func (osFS) RenameNoReplace(oldName, newName string) error {
	return &os.LinkError{Op: "rename", Old: oldName, New: newName, Err: platform.ErrNoReplaceUnsupported}
}
