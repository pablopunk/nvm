//go:build !darwin

package real

import (
	"context"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// errNoAppAttribution is the answer of a system without a positive link from a process to the app it belongs to. On
// Linux, desktop scopes hold whatever their app launched, such as an editor a terminal opened, and their names can be
// read more than one way, so force quit is unavailable rather than guessed.
var errNoAppAttribution = fmt.Errorf("force quit is not available on this system: it cannot tell for certain which app a process belongs to: %w", platform.ErrUnsupported)

// unsupportedAppProcesses answers force quit as unavailable.
type unsupportedAppProcesses struct{}

func newAppProcesses(platform.Helper) platform.AppProcesses { return unsupportedAppProcesses{} }

func (unsupportedAppProcesses) Running(context.Context) ([]platform.AppProcess, error) {
	return nil, errNoAppAttribution
}

func (unsupportedAppProcesses) ForceQuit(context.Context, platform.AppProcess) error {
	return errNoAppAttribution
}
