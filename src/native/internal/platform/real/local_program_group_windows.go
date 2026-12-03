//go:build windows

package real

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

// startInOwnProcessGroup gives the program its own process group, so its tree can be ended without the app's.
func startInOwnProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

func terminateProcessGroup(cmd *exec.Cmd) {
	runTaskKill(cmd, false)
}

func killProcessGroup(cmd *exec.Cmd) {
	runTaskKill(cmd, true)
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

// runTaskKill ends the program's whole tree with the system's own taskkill, named by its full path so the user's PATH
// cannot substitute another.
func runTaskKill(cmd *exec.Cmd, force bool) {
	if cmd.Process == nil {
		return
	}
	args := []string{"/T", "/PID", strconv.Itoa(cmd.Process.Pid)}
	if force {
		args = append([]string{"/F"}, args...)
	}
	taskkill := filepath.Join(os.Getenv("SystemRoot"), "System32", "taskkill.exe")
	_ = exec.Command(taskkill, args...).Run()
}
