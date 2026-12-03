//go:build unix

package real

import (
	"fmt"
	"os"
	"syscall"
)

// bundleFileIdentity is the identity of the file at path on disk, its device and file number, as "device:inode". It is
// "" when the file cannot be read. The macOS helper writes the same form.
func bundleFileIdentity(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d:%d", int64(stat.Dev), uint64(stat.Ino))
}
