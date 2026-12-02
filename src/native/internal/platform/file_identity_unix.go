//go:build unix

package platform

import (
	"fmt"
	"syscall"
)

// systemFileObjectID is the device and inode of a Unix file.
func systemFileObjectID(sys any) string {
	stat, ok := sys.(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d:%d", stat.Dev, stat.Ino)
}
