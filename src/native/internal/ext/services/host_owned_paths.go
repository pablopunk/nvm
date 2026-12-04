package services

import (
	"path/filepath"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// refuseHostOwnedPath refuses a file write, download, move or trash of an extension that would touch a file the host
// owns (see RefuseHostOwnedPath).
func (h *Handler) refuseHostOwnedPath(path string) error {
	return RefuseHostOwnedPath(h.deps.Files, h.deps.OS, h.deps.HostOwnedPaths, path)
}

// RefuseHostOwnedPath refuses a change of path when it touches one of owned (the MCP server config and the folder of
// its records), as configured or as resolved through a link: the path itself, anything inside an owned folder, and
// every folder that holds an owned path, so
// replacing or trashing a parent cannot take it along. Paths are compared after resolving symbolic links of the folders
// they are in, and without regard to case where goos's file systems ignore it. It is defense in depth, not a
// guarantee: any code running as the user can still write these files (see the accepted risks of docs/mcp-plan.md).
func RefuseHostOwnedPath(files platform.FS, goos string, owned []string, path string) error {
	if files == nil || len(owned) == 0 {
		return nil
	}
	target := comparablePath(files, goos, filepath.Clean(path))
	for _, root := range ownedRoots(files, goos, owned) {
		if target == root || isInside(target, root) || isInside(root, target) {
			return serviceError{
				failure: api.Failure{Code: api.CodePermission, Message: filepath.Base(path) + " is managed by Nevermind; change MCP servers in MCP Servers"},
				cause:   api.ErrPermission,
			}
		}
	}
	return nil
}

// ownedRoots are the owned paths as both the configured path (its folders resolved, the last name kept) and the file
// it resolves to, so a link at the configured place protects the folders around the link and around its target.
func ownedRoots(files platform.FS, goos string, owned []string) []string {
	roots := make([]string, 0, 2*len(owned))
	for _, entry := range owned {
		entry = filepath.Clean(entry)
		configured := filepath.Join(comparablePath(files, goos, filepath.Dir(entry)), filepath.Base(entry))
		if goos == "darwin" || goos == "windows" {
			configured = strings.ToLower(configured)
		}
		roots = append(roots, configured, comparablePath(files, goos, entry))
	}
	return roots
}

// comparablePath is path with every symbolic link it goes through resolved: the whole path when it exists, else its
// nearest existing folder with the rest appended. It is lower-cased where file names ignore case.
func comparablePath(files platform.FS, goos, path string) string {
	resolved := filepath.Clean(path)
	rest := ""
	for {
		if linked, err := files.EvalSymlinks(resolved); err == nil {
			resolved = filepath.Join(linked, rest)
			break
		}
		parent := filepath.Dir(resolved)
		if parent == resolved {
			break
		}
		rest = filepath.Join(filepath.Base(resolved), rest)
		resolved = parent
	}
	if goos == "darwin" || goos == "windows" {
		return strings.ToLower(resolved)
	}
	return resolved
}

// isInside reports whether path is strictly inside folder.
func isInside(path, folder string) bool {
	return strings.HasPrefix(path, strings.TrimSuffix(folder, string(filepath.Separator))+string(filepath.Separator))
}
