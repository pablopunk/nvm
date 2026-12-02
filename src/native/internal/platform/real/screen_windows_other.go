//go:build !darwin && !linux

package real

import "github.com/pablopunk/nvm/native/internal/platform"

// newScreenWindows is nil: this system has no capture of one window, and CapabilityScreenWindowCapture is omitted.
func newScreenWindows(platform.Helper) platform.ScreenWindows {
	return nil
}
