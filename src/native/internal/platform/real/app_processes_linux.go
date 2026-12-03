package real

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// linuxAppProcesses finds an app's processes by the file they run, and ends one through a pidfd, which names that
// process and no later one that reuses its ID.
type linuxAppProcesses struct {
	root string
	uid  int
}

func newAppProcesses(platform.Helper) platform.AppProcesses {
	return linuxAppProcesses{root: procRoot, uid: os.Getuid()}
}

// Instances returns the user's processes whose /proc/<pid>/exe is one of the app's programs, resolved through PATH and
// symbolic links. A process whose program or start time cannot be read is left out.
func (p linuxAppProcesses) Instances(_ context.Context, app platform.AppTarget) ([]platform.AppProcess, error) {
	programs := resolvedPrograms(app.Programs)
	if len(programs) == 0 {
		return nil, nil
	}
	entries, err := os.ReadDir(p.root)
	if err != nil {
		return nil, err
	}
	var out []platform.AppProcess
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		process, ok := p.identity(pid)
		if ok && programs[process.Executable] {
			out = append(out, process)
		}
	}
	return out, nil
}

// ForceQuit opens a pidfd for the process, checks through /proc that the process it holds still runs the same program
// and started at the same time, and only then sends SIGKILL through the pidfd.
func (p linuxAppProcesses) ForceQuit(_ context.Context, process platform.AppProcess) error {
	if !process.Complete() || process.PID == os.Getpid() {
		return platform.ErrNotFound
	}
	fd, err := unix.PidfdOpen(process.PID, 0)
	switch {
	case errors.Is(err, unix.ESRCH):
		return platform.ErrNotFound
	case errors.Is(err, unix.ENOSYS):
		return platform.ErrUnsupported
	case err != nil:
		return err
	}
	defer unix.Close(fd)
	if current, ok := p.identity(process.PID); !ok || current != process {
		return platform.ErrNotFound
	}
	if err := unix.PidfdSendSignal(fd, unix.SIGKILL, nil, 0); errors.Is(err, unix.ESRCH) {
		return platform.ErrNotFound
	} else if err != nil {
		return err
	}
	return nil
}

// identity reads the program and start time of a process the user owns.
func (p linuxAppProcesses) identity(pid int) (platform.AppProcess, bool) {
	dir := filepath.Join(p.root, strconv.Itoa(pid))
	info, err := os.Stat(dir)
	if err != nil {
		return platform.AppProcess{}, false
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); !ok || int(stat.Uid) != p.uid {
		return platform.AppProcess{}, false
	}
	executable, err := os.Readlink(filepath.Join(dir, "exe"))
	if err != nil {
		return platform.AppProcess{}, false
	}
	process := platform.AppProcess{PID: pid, Executable: executable, Started: processStartTicks(dir)}
	return process, process.Complete()
}

// resolvedPrograms resolves each program a launcher names to the file a process running it reports as its exe.
func resolvedPrograms(programs []string) map[string]bool {
	out := map[string]bool{}
	for _, program := range programs {
		found, err := exec.LookPath(program)
		if err != nil {
			continue
		}
		if resolved, err := filepath.EvalSymlinks(found); err == nil {
			if absolute, err := filepath.Abs(resolved); err == nil {
				out[absolute] = true
			}
		}
	}
	return out
}
