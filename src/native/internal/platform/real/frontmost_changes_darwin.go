//go:build darwin

package real

import "github.com/pablopunk/nvm/native/internal/platform"

// newFrontmostChanges follows the workspace's app activations through the Swift helper beside the app.
func newFrontmostChanges(platform.WindowManager) platform.FrontmostChanges {
	return macFrontmostChanges{binary: macosHelperPath(), stream: streamHelperLines}
}
