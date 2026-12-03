package real

import "github.com/pablopunk/nvm/native/internal/platform"

func newAppProcesses(helper platform.Helper) platform.AppProcesses {
	return macAppProcesses{macHelper: newMacHelper(helper)}
}
