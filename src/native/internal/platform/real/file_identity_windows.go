//go:build windows

package real

import (
	"io/fs"

	"github.com/pablopunk/nvm/native/internal/platform"
	"golang.org/x/sys/windows"
)

var _ platform.FileIdentities = osFS{}

// FileIdentity is the volume serial, file index, size, write time and attributes of the item at path, all read from
// one handle that does not follow a final reparse point, so an editor's save that replaces the file under the same
// name, size and time is told apart, and no fact comes from another file than the index.
func (osFS) FileIdentity(path string) (platform.FileIdentity, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return platform.FileIdentity{}, err
	}
	share := uint32(windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE)
	flags := uint32(windows.FILE_FLAG_OPEN_REPARSE_POINT | windows.FILE_FLAG_BACKUP_SEMANTICS)
	handle, err := windows.CreateFile(name, 0, share, nil, windows.OPEN_EXISTING, flags, 0)
	if err != nil {
		return platform.FileIdentity{}, &fs.PathError{Op: "open", Path: path, Err: err}
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	var byHandle windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &byHandle); err != nil {
		return platform.FileIdentity{}, &fs.PathError{Op: "stat", Path: path, Err: err}
	}
	facts := windowsHandleFacts{
		volumeSerial: byHandle.VolumeSerialNumber, indexHigh: byHandle.FileIndexHigh, indexLow: byHandle.FileIndexLow,
		sizeHigh: byHandle.FileSizeHigh, sizeLow: byHandle.FileSizeLow, attributes: byHandle.FileAttributes,
		modTimeNs: byHandle.LastWriteTime.Nanoseconds(),
	}
	return facts.identity(), nil
}
