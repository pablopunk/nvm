//go:build !unix

package platform

// systemFileObjectID is empty where a FileInfo carries no object id, as on Windows: the identity is then the size,
// modification time and mode alone.
func systemFileObjectID(any) string { return "" }
