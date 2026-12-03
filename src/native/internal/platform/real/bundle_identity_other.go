//go:build !unix

package real

// bundleFileIdentity is unknown where the system reports no device and file number, so no bundle there is complete.
func bundleFileIdentity(string) string { return "" }
