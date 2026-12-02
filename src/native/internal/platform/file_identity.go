package platform

import "io/fs"

// FileIdentity names one version of a file or folder: the file system object, where the system gives it an id, with
// its size, modification time and mode. A change that a person approved for one version is refused when another stands
// at the path, such as a file edited or replaced between the question and the change.
type FileIdentity struct {
	ID        string `json:"id,omitempty"`
	Size      int64  `json:"size"`
	ModTimeNs int64  `json:"modTimeNs"`
	Mode      uint32 `json:"mode"`
}

// FileIdentityOf is the identity of what info describes. Take info from Lstat, so a symbolic link names itself.
func FileIdentityOf(info fs.FileInfo) FileIdentity {
	return FileIdentity{ID: fileObjectID(info), Size: info.Size(), ModTimeNs: info.ModTime().UnixNano(), Mode: uint32(info.Mode())}
}

// fileObjectIDer is a FileInfo that names its file system object itself, as the fake file system's does.
type fileObjectIDer interface {
	FileObjectID() string
}

func fileObjectID(info fs.FileInfo) string {
	if named, ok := info.(fileObjectIDer); ok {
		return named.FileObjectID()
	}
	return systemFileObjectID(info.Sys())
}
