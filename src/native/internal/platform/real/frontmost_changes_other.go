//go:build !darwin

package real

import "github.com/pablopunk/nvm/native/internal/platform"

// newFrontmostChanges polls the window manager where it can name the front app (X11), and is nil where there is none
// (Wayland without a window tool, Windows).
func newFrontmostChanges(windows platform.WindowManager) platform.FrontmostChanges {
	return pollFrontmostChangesOf(windows)
}
