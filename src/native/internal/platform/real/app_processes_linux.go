package real

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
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
// symbolic links. A process whose program or start time cannot be read is left out, and so is Nevermind. A shared
// launcher, such as an interpreter, runs other apps too, so an app that starts through one, or whose program also runs
// with other arguments than its launcher passes, cannot be told apart and answers ErrUnsupported.
func (p linuxAppProcesses) Instances(_ context.Context, app platform.AppTarget) ([]platform.AppProcess, error) {
	for _, program := range app.Programs {
		if isSharedLauncher(program) {
			return nil, sharedLauncherError(program)
		}
	}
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
		if err != nil || pid == os.Getpid() {
			continue
		}
		process, ok := p.identity(pid)
		if !ok || !programs[process.Executable] {
			continue
		}
		if !startedWithArguments(p.commandLine(pid), app.Arguments) {
			return nil, sharedLauncherError(process.Executable)
		}
		out = append(out, process)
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

// sharedLaunchers are programs that start many apps, so the file a process runs does not say which app it is.
var sharedLaunchers = map[string]bool{
	"java": true, "python": true, "python2": true, "python3": true, "node": true, "nodejs": true, "electron": true,
	"sh": true, "bash": true, "dash": true, "zsh": true, "env": true, "flatpak": true, "snap": true, "perl": true,
	"ruby": true, "mono": true, "dotnet": true, "wine": true, "appimage-run": true, "gjs": true, "deno": true,
	"bun": true, "php": true, "lua": true, "xdg-open": true, "gtk-launch": true, "exec": true,
}

func isSharedLauncher(program string) bool {
	base := filepath.Base(program)
	return sharedLaunchers[base] || strings.HasPrefix(base, "python3.") || strings.HasSuffix(base, ".AppImage")
}

func sharedLauncherError(program string) error {
	return fmt.Errorf("force quit cannot tell this app's processes from other programs that %s runs: %w", filepath.Base(program), platform.ErrUnsupported)
}

// commandLine reads the arguments a process was started with, after its program. Nil when they cannot be read.
func (p linuxAppProcesses) commandLine(pid int) []string {
	raw, err := os.ReadFile(filepath.Join(p.root, strconv.Itoa(pid), "cmdline"))
	if err != nil || len(raw) == 0 {
		return nil
	}
	words := strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
	return words[1:]
}

// startedWithArguments reports whether a process's arguments begin with the ones its launcher passes. Arguments that
// cannot be read never match a launcher that passes some.
func startedWithArguments(started, launcher []string) bool {
	return len(started) >= len(launcher) && slices.Equal(started[:len(launcher)], launcher)
}
