//go:build !darwin

package real

// pasteboardChangeCount reports that this OS has no clipboard change counter Nevermind can read.
func pasteboardChangeCount() (uint64, bool) {
	return 0, false
}
