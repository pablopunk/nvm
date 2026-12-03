package apps

import (
	"errors"
	"os"
	"path"
	"strings"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// ErrUnattributableApp is a quit that cannot tell which processes are the app's, so it signals none.
var ErrUnattributableApp = errors.New("cannot tell which process is this app: its desktop entry starts a shared program, such as java or python, or a program Nevermind cannot find")

// ProcessMatcher picks the processes of one quit from the process table.
type ProcessMatcher func(list []platform.Process) []int

// ByName picks the processes named by names, as SignalablePIDs does. Only a caller that already confirmed the effect
// with the user, such as a force quit, may quit by name: a name never proves which app a process belongs to.
func ByName(names []string) ProcessMatcher {
	return func(list []platform.Process) []int { return SignalablePIDs(list, names, -1) }
}

// sharedPrograms run many apps, so a process running one of them is never attributed to an app by its program.
var sharedPrograms = map[string]bool{
	"java": true, "node": true, "nodejs": true, "deno": true, "bun": true, "perl": true, "ruby": true, "php": true,
	"sh": true, "bash": true, "dash": true, "zsh": true, "fish": true, "env": true, "exec": true, "nohup": true,
	"setsid": true, "flatpak": true, "snap": true, "bwrap": true, "electron": true, "wine": true, "wine64": true,
	"mono": true, "dotnet": true, "gjs": true, "qml": true, "xdg-open": true, "gtk-launch": true, "gio": true,
	"steam": true, "appimagelauncher": true, "systemd-run": true, "dbus-launch": true, "sudo": true, "pkexec": true,
}

// isSharedProgram reports whether a program name is a shared interpreter or launcher, python and its versions included.
func isSharedProgram(name string) bool {
	name = strings.ToLower(name)
	return sharedPrograms[name] || strings.HasPrefix(name, "python") || strings.HasPrefix(name, "java")
}

// appProcesses picks the processes that are positively the app's: on Linux, those whose program file is the one the
// app's desktop entry starts, found by its full path, never by a process name. An entry that starts a shared program,
// or one Nevermind cannot find, attributes no process, and the quit is refused with ErrUnattributableApp. Elsewhere
// the processes are picked by the app's name, as before.
func (s *Services) appProcesses(app App) (ProcessMatcher, error) {
	if s.platform != "linux" {
		names := s.ProcessNames(app)
		if len(names) == 0 {
			return nil, platform.ErrNotFound
		}
		return ByName(names), nil
	}
	programs := s.entryProgramFiles(app)
	if len(programs) == 0 {
		return nil, ErrUnattributableApp
	}
	return runningAnyOf(programs), nil
}

// runningAnyOf picks the processes whose program file is one of programs.
func runningAnyOf(programs map[string]bool) ProcessMatcher {
	return func(list []platform.Process) []int {
		var pids []int
		for _, process := range list {
			if process.Executable != "" && programs[process.Executable] {
				pids = append(pids, process.PID)
			}
		}
		return pids
	}
}

// entryProgramFiles is the program file the app's desktop entry starts, as its path and with its links resolved, or
// nothing when the entry starts a shared program or one that cannot be found on disk.
func (s *Services) entryProgramFiles(app App) map[string]bool {
	if s.ports.FS == nil || path.Ext(app.Path) != ".desktop" {
		return nil
	}
	data, err := s.ports.FS.ReadFile(app.Path)
	if err != nil {
		return nil
	}
	entry, ok := ParseDesktopEntry(string(data))
	if !ok {
		return nil
	}
	program := entryProgram(entry.Command)
	if program == "" || isSharedProgram(path.Base(program)) {
		return nil
	}
	located := s.locateProgram(program)
	if located == "" {
		return nil
	}
	files := map[string]bool{located: true}
	if resolved, err := s.ports.FS.EvalSymlinks(located); err == nil {
		files[resolved] = true
	}
	return files
}

// entryProgram is the first word of an Exec line after env and environment assignments, as written: a path or a name.
// env replaces itself with the program, so the process runs the program's own file.
func entryProgram(command string) string {
	words := shellWords(strings.TrimSpace(command))
	for len(words) > 0 && (envAssignmentPattern.MatchString(words[0]) || path.Base(words[0]) == "env") {
		words = words[1:]
	}
	if len(words) == 0 {
		return ""
	}
	return words[0]
}

// locateProgram is the absolute path of a program: itself when absolute, else the first file of that name in PATH.
// Desktop entries are Linux's, so paths are slash-separated whatever system reads them.
func (s *Services) locateProgram(program string) string {
	if path.IsAbs(program) {
		if _, err := s.ports.FS.Stat(program); err != nil {
			return ""
		}
		return program
	}
	if strings.Contains(program, "/") {
		return ""
	}
	for _, dir := range strings.Split(os.Getenv("PATH"), ":") {
		if !path.IsAbs(dir) {
			continue
		}
		candidate := path.Join(dir, program)
		if info, err := s.ports.FS.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}
