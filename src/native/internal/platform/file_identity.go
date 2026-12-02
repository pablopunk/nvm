package platform

import (
	"errors"
	"io/fs"
)

// FileIdentity names one version of a file or folder: the volume it is on and its file system object there, as the
// system numbers them (the device and inode on Unix, the volume serial and file index on Windows), with its size,
// modification time and mode. A change that a person approved for one version is refused when another stands at the
// path, such as a file edited or replaced between the question and the change.
type FileIdentity struct {
	Device    string `json:"device,omitempty"`
	ID        string `json:"id,omitempty"`
	Size      int64  `json:"size"`
	ModTimeNs int64  `json:"modTimeNs"`
	Mode      uint32 `json:"mode"`
}

// FileIdentities is a file system that names the identity of an item, without following a final symbolic link.
type FileIdentities interface {
	FileIdentity(path string) (FileIdentity, error)
}

// ErrNoFileIdentity is what ReadFileIdentity returns for a file system that cannot name the items it holds.
var ErrNoFileIdentity = errors.New("this file system cannot tell one file from another")

// ReadFileIdentity is the identity of the item at path. It fails with an error matching fs.ErrNotExist when nothing is
// there, and with ErrNoFileIdentity when files cannot name its items, so a guarded change never falls back to a weaker
// identity.
func ReadFileIdentity(files FS, path string) (FileIdentity, error) {
	named, ok := files.(FileIdentities)
	if !ok {
		return FileIdentity{}, ErrNoFileIdentity
	}
	identity, err := named.FileIdentity(path)
	if err != nil {
		return FileIdentity{}, err
	}
	if identity.Device == "" || identity.ID == "" {
		return FileIdentity{}, ErrNoFileIdentity
	}
	return identity, nil
}

// FileIdentityWith is the identity of what info describes, on device and as object id.
func FileIdentityWith(info fs.FileInfo, device, id string) FileIdentity {
	return FileIdentity{Device: device, ID: id, Size: info.Size(), ModTimeNs: info.ModTime().UnixNano(), Mode: uint32(info.Mode())}
}

// NoReplaceRename is a file system that moves an item only to a free name, as one atomic step.
type NoReplaceRename interface {
	// RenameNoReplace moves oldName to newName. It fails with an error matching fs.ErrExist when anything stands at
	// newName, and with ErrNoReplaceUnsupported where the system or the volume cannot refuse atomically; it never
	// replaces anything.
	RenameNoReplace(oldName, newName string) error
}

// ErrNoReplaceUnsupported is what RenameNoReplace returns where it cannot move without the risk of replacing.
var ErrNoReplaceUnsupported = errors.New("this system or volume cannot move a file without the risk of replacing another")
