//go:build !linux && !windows

package real

import (
	"os/exec"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// programCommand runs the program by path. This OS cannot run a file from a handle, so Start checks the files again
// after the start.
func programCommand(opened *openedProgram, args []string) (*exec.Cmd, bool, error) {
	return exec.Command(opened.identity.Path, args...), false, nil
}

// runsFromHandle is false: this OS cannot run a file from a handle.
func runsFromHandle(platform.ProgramIdentity) bool {
	return false
}

// runningExecutable is unknown here; the files are checked again instead.
func runningExecutable(*exec.Cmd) (string, bool) {
	return "", false
}
