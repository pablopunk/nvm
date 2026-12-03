//go:build !darwin

package real

import "github.com/pablopunk/nvm/native/internal/platform"

// newWorkspaceWatches polls the window manager for the front app where it can name it (X11), and is nil where there
// is none (Wayland without a window tool, Windows). No system here reports app launches and quits as events, so that
// watch is nil (see appLifecycleCapable).
func newWorkspaceWatches(windows platform.WindowManager) (platform.FrontmostChanges, platform.AppLifecycleChanges) {
	return pollFrontmostChangesOf(windows), nil
}
