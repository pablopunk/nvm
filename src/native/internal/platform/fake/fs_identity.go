package fake

import (
	"fmt"
	"io/fs"
	"path"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// rootDevice is the device of every item no Mount covers.
const rootDevice = "fake-root"

var (
	_ platform.FileIdentities  = (*FS)(nil)
	_ platform.NoReplaceRename = (*FS)(nil)
)

// Mount puts folder and everything below it on device, as a mounted volume is, so a test can model a change that
// crosses into another volume.
func (f *FS) Mount(folder, device string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.mounts == nil {
		f.mounts = map[string]string{}
	}
	f.mounts[cleanKey(folder)] = device
}

// FileIdentity names the node at name, as an inode names a file: a file written in place keeps it, one renamed over it
// does not. The device is the one of the nearest folder Mount covers.
func (f *FS) FileIdentity(name string) (platform.FileIdentity, error) {
	info, err := f.Lstat(name)
	if err != nil {
		return platform.FileIdentity{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return platform.FileIdentityWith(info, f.deviceLocked(cleanKey(name)), fmt.Sprintf("%p", info.(fileInfo).node)), nil
}

func (f *FS) deviceLocked(key string) string {
	for current := key; ; current = path.Dir(current) {
		if device, ok := f.mounts[current]; ok {
			return device
		}
		if current == "/" {
			return rootDevice
		}
	}
}

// RenameNoReplace moves oldName to newName only when nothing stands at newName, in one step under the lock.
func (f *FS) RenameNoReplace(oldName, newName string) error {
	if err := f.faults.take(OpRename); err != nil {
		return pathError("rename", oldName, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, taken := f.nodes[cleanKey(newName)]; taken {
		return pathError("rename", newName, fs.ErrExist)
	}
	return f.renameLocked(oldName, newName)
}
