//go:build !linux && !darwin

package real

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// unsupportedAppProcesses answers force quit as unavailable: this system has no process handle the app can hold
// across the check and the signal.
type unsupportedAppProcesses struct{}

func newAppProcesses(platform.Helper) platform.AppProcesses { return unsupportedAppProcesses{} }

func (unsupportedAppProcesses) Instances(context.Context, platform.AppTarget) ([]platform.AppProcess, error) {
	return nil, platform.ErrUnsupported
}

func (unsupportedAppProcesses) ForceQuit(context.Context, platform.AppProcess) error {
	return platform.ErrUnsupported
}
