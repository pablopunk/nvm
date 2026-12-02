package guard

import (
	"path/filepath"
	"strings"
)

// Reasons of a refused change.
const (
	HomeItselfReason = "the home folder itself cannot be changed"
	ProtectedReason  = "changing hidden folders, system folders or apps is blocked"
)

// systemHomeFolders are the home folders the system and apps own, which hold settings, caches and app data: the macOS
// Library, the Windows AppData and the user's own Applications.
var systemHomeFolders = []string{"library", "appdata", "applications"}

// CheckChange decides whether a change may write, move or trash raw, and returns the path it acts on: raw with every
// symbolic link resolved. The change must stay where a read may go and below the home folder, and both raw as spelled
// and where it resolves must stay outside hidden files and folders, the system's own home folders and app bundles.
func (g *Guard) CheckChange(raw, cwd string) (string, Decision) {
	if decision := g.Check(raw, cwd); !decision.Allow {
		return "", decision
	}
	home := g.state().home
	spelled := lexicalPath(raw, cwd, home)
	resolved := g.Resolve(raw, cwd)
	for _, candidate := range []string{spelled, resolved} {
		if decision := changeableInHome(candidate, home); !decision.Allow {
			return "", decision
		}
	}
	return resolved, Decision{Allow: true}
}

// changeableInHome refuses a path that is not strictly below home, or that passes through a hidden item, a system home
// folder or an app bundle. The home prefix compares exactly, so a sibling of home that differs only in case is outside;
// the protected names compare in every spelling that reads as them, so a check refuses rather than misses.
func changeableInHome(path, home string) Decision {
	relative, below := relativeBelowHome(path, home)
	if !below {
		return Decision{Reason: OutsideReason}
	}
	if relative == "" {
		return Decision{Reason: HomeItselfReason}
	}
	parts := strings.Split(relative, string(filepath.Separator))
	if isSystemHomeFolder(comparableName(parts[0])) {
		return Decision{Reason: ProtectedReason}
	}
	for _, part := range parts {
		if isProtectedName(part) || isProtectedName(comparableName(part)) {
			return Decision{Reason: ProtectedReason}
		}
	}
	return Decision{Allow: true}
}

// relativeBelowHome is path after the cleaned home and its separator, or "" for home itself. It compares bytes, never
// folding case or volume spelling as filepath.Rel does on Windows, so only the exact home and what is below it pass.
func relativeBelowHome(path, home string) (string, bool) {
	path, home = filepath.Clean(path), filepath.Clean(home)
	if path == home {
		return "", true
	}
	prefix := home
	if !strings.HasSuffix(prefix, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
	}
	if !strings.HasPrefix(path, prefix) {
		return "", false
	}
	return path[len(prefix):], true
}

func isProtectedName(name string) bool {
	return strings.HasPrefix(name, ".") || isAppBundle(name) || readsAsAnotherName(name)
}

// readsAsAnotherName reports a name some systems read as a different one: Windows drops a trailing dot or space, so
// "AppData." is AppData, and takes a colon for a stream of the file before it.
func readsAsAnotherName(name string) bool {
	return strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") || strings.Contains(name, ":")
}

func isSystemHomeFolder(name string) bool {
	for _, folder := range systemHomeFolders {
		if name == folder {
			return true
		}
	}
	return false
}

// isAppBundle reports whether a folder name is an app: a macOS bundle, which the system treats as one file.
func isAppBundle(name string) bool {
	return strings.HasSuffix(name, ".app")
}
