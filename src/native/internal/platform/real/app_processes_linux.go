package real

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// linuxAppProcesses finds an app's processes by the launch scope the desktop started them in, and ends one through a
// pidfd, which names that process and no later one that reuses its ID.
type linuxAppProcesses struct {
	root string
	uid  int
}

func newAppProcesses(platform.Helper) platform.AppProcesses {
	return linuxAppProcesses{root: procRoot, uid: os.Getuid()}
}

// errNoAppScope is the answer for an app none of whose processes runs in a desktop app scope: without one, nothing tells
// its processes apart from another app's.
var errNoAppScope = fmt.Errorf("force quit needs the desktop to have started this app in its own app scope, and none of its processes runs in one: %w", platform.ErrUnsupported)

// Instances returns the user's processes whose cgroup is an app scope of the desktop file ID app.DesktopID, as systemd
// names the units a desktop starts apps in. Nevermind and processes whose program or start time cannot be read are left
// out. An app with no such process answers that force quit is unavailable for it.
func (p linuxAppProcesses) Instances(_ context.Context, app platform.AppTarget) ([]platform.AppProcess, error) {
	if app.DesktopID == "" {
		return nil, errNoAppScope
	}
	entries, err := os.ReadDir(p.root)
	if err != nil {
		return nil, err
	}
	var out []platform.AppProcess
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid == os.Getpid() {
			continue
		}
		if id, ok := p.scopeDesktopID(pid); !ok || id != app.DesktopID {
			continue
		}
		if process, ok := p.identity(pid); ok {
			out = append(out, process)
		}
	}
	if len(out) == 0 {
		return nil, errNoAppScope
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

// scopeDesktopID reads the desktop file ID of the app scope the process runs in, from its unified cgroup path.
func (p linuxAppProcesses) scopeDesktopID(pid int) (string, bool) {
	raw, err := os.ReadFile(filepath.Join(p.root, strconv.Itoa(pid), "cgroup"))
	if err != nil {
		return "", false
	}
	return appScopeDesktopID(string(raw))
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
