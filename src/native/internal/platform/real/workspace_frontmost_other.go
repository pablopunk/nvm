//go:build !darwin

package real

import "github.com/pablopunk/nvm/native/internal/platform"

// workspaceFrontmostApp has no in-process source off macOS, so the Launch Services fallback answers.
func workspaceFrontmostApp() (app platform.WindowApp, found, available bool) {
	return platform.WindowApp{}, false, false
}
