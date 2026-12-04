package platform

import (
	"fmt"
	"path"
	"regexp"
	"strings"
)

// NevermindLaunchUnitLauncher is the launcher segment of the units Nevermind puts the apps it opens in, as GNOME Shell
// uses "gnome": app-nevermind-<escaped desktop ID>-<n>.scope.
const NevermindLaunchUnitLauncher = "nevermind"

// DesktopFileID is the desktop file ID of an entry path: its path below an applications folder, with slashes as dashes
// and without .desktop, as the XDG desktop entry spec defines it. A path outside one has no ID, and so has one that is
// not absolute and clean, so a ".." cannot name another ID than the entry the launch opens.
func DesktopFileID(entryPath string) string {
	if !path.IsAbs(entryPath) || path.Clean(entryPath) != entryPath || path.Ext(entryPath) != ".desktop" {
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

// EscapeUnitName escapes a name for a systemd unit as systemd-escape does: every byte but ASCII letters, digits, ":",
// "_" and a "." that does not lead becomes \xNN, a dash included, so an escaped name holds no dash.
func EscapeUnitName(name string) string {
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

// AppLaunchScope is the scope a launcher puts an app's processes in: app-<launcher>-<escaped desktop ID>-<n>.scope.
// The instance n holds no dash.
func AppLaunchScope(launcher, desktopID, instance string) string {
	return "app-" + launcher + "-" + EscapeUnitName(desktopID) + "-" + instance + ".scope"
}

// ControlGroupLaunchedDesktopID reports whether a control group path lies in a unit a desktop launch made for the
// desktop file ID, at any depth, so a process an app moved to …/app-x-1.scope/workers still counts as the app's.
func ControlGroupLaunchedDesktopID(controlGroup, desktopID string) bool {
	if desktopID == "" {
		return false
	}
	escaped := EscapeUnitName(desktopID)
	for _, component := range strings.Split(controlGroup, "/") {
		if UnitLaunchedDesktopID(component, escaped) || snapUnitLaunchedDesktopID(component, desktopID) {
			return true
		}
	}
	return false
}

// UnitLaunchedDesktopID reports whether unit is a unit a desktop launch makes for the escaped desktop ID, by the XDG
// application unit names systemd documents: app[-<launcher>]-<ID>-<RANDOM>.scope and
// app[-<launcher>]-<ID>[@<RANDOM>].service. An escaped ID holds no dash, so the dashes split the name exactly; an empty
// segment, or a name of any other shape, matches nothing.
func UnitLaunchedDesktopID(unit, escapedID string) bool {
	if escapedID == "" {
		return false
	}
	if name, isScope := strings.CutSuffix(unit, ".scope"); isScope {
		tokens := strings.Split(name, "-")
		n := len(tokens)
		return tokens[0] == "app" && (n == 3 || n == 4) && noEmpty(tokens) && tokens[n-2] == escapedID
	}
	if name, isService := strings.CutSuffix(unit, ".service"); isService {
		name, _, _ = strings.Cut(name, "@")
		tokens := strings.Split(name, "-")
		n := len(tokens)
		return tokens[0] == "app" && (n == 2 || n == 3) && noEmpty(tokens) && tokens[n-1] == escapedID
	}
	return false
}

// snapScopeInstance is the UUID that ends a snap's scope.
var snapScopeInstance = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// snapUnitLaunchedDesktopID reports whether unit is the scope snapd makes for the app of a snap desktop ID
// <snap>_<app>: snap.<snap>.<app>-<uuid>.scope. A parallel install's desktop ID names its instance <snap>+<key>, and
// its scope <snap>_<key>.
func snapUnitLaunchedDesktopID(unit, desktopID string) bool {
	snap, app, isSnap := strings.Cut(desktopID, "_")
	if !isSnap || snap == "" || app == "" || strings.HasPrefix(snap, "+") || strings.HasSuffix(snap, "+") {
		return false
	}
	instanceName := strings.Replace(snap, "+", "_", 1)
	name, isScope := strings.CutSuffix(unit, ".scope")
	instance, named := strings.CutPrefix(name, "snap."+instanceName+"."+app+"-")
	return isScope && named && snapScopeInstance.MatchString(instance)
}

func noEmpty(tokens []string) bool {
	for _, token := range tokens {
		if token == "" {
			return false
		}
	}
	return true
}
