//go:build unix

package real

import (
	"os"
	"strconv"
	"syscall"

	"github.com/pablopunk/nvm/native/internal/platform"
)

var _ platform.FileIdentities = osFS{}

// FileIdentity is the device and inode of the item at path, which a final symbolic link names itself.
func (osFS) FileIdentity(path string) (platform.FileIdentity, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return platform.FileIdentity{}, err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return platform.FileIdentity{}, platform.ErrNoFileIdentity
	}
	return platform.FileIdentityWith(info, strconv.FormatUint(uint64(stat.Dev), 10), strconv.FormatUint(uint64(stat.Ino), 10)), nil
}
