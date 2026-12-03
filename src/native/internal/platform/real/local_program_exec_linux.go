package real

import (
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// heldProgramDescriptor is the descriptor the checked program file gets in the child: the first of ExtraFiles.
const heldProgramDescriptor = "/proc/self/fd/3"

// programCommand runs a native executable from the checked handle itself, so a file swapped in at the path after
// the check never runs. A script still runs by path, because interpreters resolve the script's own folder from it.
func programCommand(opened *openedProgram, args []string) (*exec.Cmd, bool, error) {
	cmd := exec.Command(opened.identity.Path, args...)
	if !opened.native {
		return cmd, false, nil
	}
	cmd.Path = heldProgramDescriptor
	cmd.ExtraFiles = []*os.File{opened.file}
	return cmd, true, nil
}

// runsFromHandle: a native executable runs from the checked handle; a script runs by path.
func runsFromHandle(identity platform.ProgramIdentity) bool {
	return len(identity.Interpreters) == 0
}

// runningExecutable is the executable the kernel reports for a started process.
func runningExecutable(cmd *exec.Cmd) (string, bool) {
	if cmd.Process == nil {
		return "", false
	}
	path, err := os.Readlink("/proc/" + strconv.Itoa(cmd.Process.Pid) + "/exe")
	if err != nil {
		return "", false
	}
	return strings.TrimSuffix(path, " (deleted)"), true
}
