//go:build darwin

package real

import "github.com/pablopunk/nvm/native/internal/platform"

// newWorkspaceWatches follows the workspace's app activations, launches and terminations through one Swift helper
// beside the app, shared by both watches.
func newWorkspaceWatches(platform.WindowManager) (platform.FrontmostChanges, platform.AppLifecycleChanges) {
	shared := newSharedHelperStream(macosHelperPath(), workspaceWatchArgs, streamHelperLines, isFrontmostRecord)
	return macFrontmostChanges{subscribe: shared.Subscribe}, macAppLifecycle{subscribe: shared.Subscribe}
}
