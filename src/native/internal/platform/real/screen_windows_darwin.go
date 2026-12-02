//go:build darwin

package real

import (
	"os"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// newScreenWindows names windows from the helper's window list and captures them with the system screenshot tool.
func newScreenWindows(helper platform.Helper) platform.ScreenWindows {
	return macScreenWindows{helper: newMacHelper(helper), ownPID: os.Getpid()}
}
