//go:build windows

package real

import (
	"os"

	"github.com/pablopunk/nvm/native/internal/platform"
	"golang.org/x/sys/windows"
)

var _ platform.FileIdentities = osFS{}

// FileIdentity is the volume serial and file index of the item at path, read from a handle that does not follow a
// final reparse point, so an editor's save that replaces the file under the same name, size and time is told apart.
func (osFS) FileIdentity(path string) (platform.FileIdentity, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return platform.FileIdentity{}, err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return platform.FileIdentity{}, err
	}
	share := uint32(windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE)
	flags := uint32(windows.FILE_FLAG_OPEN_REPARSE_POINT | windows.FILE_FLAG_BACKUP_SEMANTICS)
	handle, err := windows.CreateFile(name, 0, share, nil, windows.OPEN_EXISTING, flags, 0)
	if err != nil {
		return platform.FileIdentity{}, err
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	var byHandle windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &byHandle); err != nil {
		return platform.FileIdentity{}, err
	}
	device, id := volumeSerialAndFileIndex(byHandle.VolumeSerialNumber, byHandle.FileIndexHigh, byHandle.FileIndexLow)
	return platform.FileIdentityWith(info, device, id), nil
}
