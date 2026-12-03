package apps

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// ErrUnattributableApp is a quit that cannot tell which processes are the app's, so it signals none.
var ErrUnattributableApp = errors.New("cannot tell which process is this app: it does not run in the session unit its " +
	"desktop launch gives it, for example because it was started from a terminal, so it was left running")

// ProcessMatcher picks the processes of one quit from the process table.
type ProcessMatcher func(list []platform.Process) []int

// ByName picks the processes named by names, as SignalablePIDs does. Only a caller that already confirmed the effect
// with the user, such as a force quit, may quit by name: a name never proves which app a process belongs to.
func ByName(names []string) ProcessMatcher {
	return func(list []platform.Process) []int { return SignalablePIDs(list, names, -1) }
}

// appProcesses picks the processes that are positively the app's. On Linux that is the process tree a desktop launch
// put in the systemd unit named for the app's desktop entry (app-[launcher-]<id>-<n>.scope or
// app-[launcher-]<id>[@<n>].service), by the exact, escaped desktop file ID. The Exec line, a process name and a
// program path are never evidence: a shared runtime, a symlink to one, a wrapper or an env PATH can make any of them
// name another app's processes. Elsewhere the processes are picked by the app's name, as before.
func (s *Services) appProcesses(app App) (ProcessMatcher, error) {
	if s.platform != "linux" {
		names := s.ProcessNames(app)
		if len(names) == 0 {
			return nil, platform.ErrNotFound
		}
		return ByName(names), nil
	}
	id := desktopFileID(app.Path)
	if id == "" {
		return nil, ErrUnattributableApp
	}
	return inLaunchUnitOf(escapeUnitName(id)), nil
}

// attributedQuitProcesses is appProcesses for a quit: on Linux, an app that appears to run, by the names the running
// status reads, while no process runs in its launch unit is refused rather than reported as not running.
func (s *Services) attributedQuitProcesses(app App) (ProcessMatcher, error) {
	match, err := s.appProcesses(app)
	if err != nil || s.platform != "linux" || s.Quitter == nil || s.Quitter.Processes == nil {
		return match, err
	}
	list, err := s.Quitter.Processes.List()
	if err != nil {
		return nil, err
	}
	if len(match(list)) == 0 && len(SignalablePIDs(list, s.ProcessNames(app), -1)) > 0 {
		return nil, ErrUnattributableApp
	}
	return match, nil
}

// inLaunchUnitOf picks the processes whose systemd unit a desktop launch made for the escaped desktop file ID.
func inLaunchUnitOf(escapedID string) ProcessMatcher {
	return func(list []platform.Process) []int {
		var pids []int
		for _, process := range list {
			if unitLaunchedDesktopID(process.Unit, escapedID) {
				pids = append(pids, process.PID)
			}
		}
		return pids
	}
}

// unitLaunchedDesktopID reports whether unit is the unit a desktop launch makes for the escaped ID, by the XDG
// application unit names systemd documents: app[-<launcher>]-<ID>-<RANDOM>.scope and app[-<launcher>]-<ID>[@<RANDOM>].service.
// An escaped ID holds no dash, so the dashes split the name exactly; a name of any other shape matches nothing.
func unitLaunchedDesktopID(unit, escapedID string) bool {
	if escapedID == "" {
		return false
	}
	if name, isScope := strings.CutSuffix(unit, ".scope"); isScope {
		tokens := strings.Split(name, "-")
		n := len(tokens)
		return tokens[0] == "app" && (n == 3 || n == 4) && tokens[n-2] == escapedID && tokens[n-1] != ""
	}
	if name, isService := strings.CutSuffix(unit, ".service"); isService {
		name, _, _ = strings.Cut(name, "@")
		tokens := strings.Split(name, "-")
		n := len(tokens)
		return tokens[0] == "app" && (n == 2 || n == 3) && tokens[n-1] == escapedID
	}
	return false
}

// desktopFileID is the desktop file ID of an entry path: its path below an applications folder, with slashes as
// dashes and without .desktop, as the XDG desktop entry spec defines it. A path outside one has no ID.
func desktopFileID(entryPath string) string {
	if path.Ext(entryPath) != ".desktop" {
		return ""
	}
	const folder = "/applications/"
	at := strings.LastIndex(entryPath, folder)
	if at < 0 {
		return ""
	}
	relative := strings.TrimSuffix(entryPath[at+len(folder):], ".desktop")
	return strings.ReplaceAll(relative, "/", "-")
}

// escapeUnitName escapes a name for a systemd unit as systemd-escape does: every byte but ASCII letters, digits, ":",
// "_" and a "." that does not lead becomes \xNN, a dash included.
func escapeUnitName(name string) string {
	var escaped strings.Builder
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == ':', c == '_', c == '.' && i > 0:
			escaped.WriteByte(c)
		default:
			fmt.Fprintf(&escaped, `\x%02x`, c)
		}
	}
	return escaped.String()
}
