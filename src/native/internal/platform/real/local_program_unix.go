//go:build unix

package real

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"strconv"
	"syscall"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// openedFileIdentity is the device and inode of an open file, read from the handle itself.
func openedFileIdentity(_ *os.File, info fs.FileInfo) (platform.FileIdentity, error) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return platform.FileIdentity{}, platform.ErrNoFileIdentity
	}
	return platform.FileIdentityWith(info, strconv.FormatUint(uint64(stat.Dev), 10), strconv.FormatUint(uint64(stat.Ino), 10)), nil
}

// startInOwnProcessGroup puts the program in a new process group, so stopping it also stops the children it spawned,
// such as the node process behind npx, even after the program itself has exited.
func startInOwnProcessGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

// processGroup is a started program's process group, named by the program's pid.
type processGroup struct {
	pid int
}

// adoptAndResumeProcessTree names the program's process group; the program already runs.
func adoptAndResumeProcessTree(cmd *exec.Cmd) (processTree, error) {
	if cmd.Process == nil {
		return nil, errors.New("the program did not start")
	}
	return processGroup{pid: cmd.Process.Pid}, nil
}

func (g processGroup) terminate() { _ = syscall.Kill(-g.pid, syscall.SIGTERM) }

func (g processGroup) kill() { _ = syscall.Kill(-g.pid, syscall.SIGKILL) }

func (g processGroup) release() {}
