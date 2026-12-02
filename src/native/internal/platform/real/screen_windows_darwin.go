//go:build darwin

package real

import (
	"os"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// newScreenWindows names and captures windows in the helper, from the system window list.
func newScreenWindows(helper platform.Helper) platform.ScreenWindows {
	return macScreenWindows{helper: newMacHelper(helper), ownPID: os.Getpid()}
}
