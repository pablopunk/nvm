//go:build !darwin

package real

import "github.com/pablopunk/nvm/native/internal/platform"

// newScreenWindows is nil: only macOS captures one window alone, and CapabilityScreenWindowCapture is omitted here.
func newScreenWindows(platform.Helper) platform.ScreenWindows {
	return nil
}
