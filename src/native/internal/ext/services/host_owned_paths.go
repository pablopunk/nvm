package services

import (
	"path/filepath"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// refuseHostOwnedPath refuses a file write, move or trash that would touch a file the host owns: the MCP server config
// and the folder of its records. Both paths are compared after resolving symbolic links of the folders they are in (the
// file itself may not exist yet), and without regard to case where the file system ignores it, so a link or another
// spelling reaches the same refusal.
func (h *Handler) refuseHostOwnedPath(path string) error {
	target := h.comparablePath(path)
	for _, owned := range h.deps.HostOwnedPaths {
		root := h.comparablePath(owned)
		if target == root || strings.HasPrefix(target, root+string(filepath.Separator)) {
			return serviceError{
				failure: api.Failure{Code: api.CodePermission, Message: filepath.Base(path) + " is managed by Nevermind; change MCP servers in MCP Servers"},
				cause:   api.ErrPermission,
			}
		}
	}
	return nil
}

// comparablePath is path with every symbolic link it goes through resolved: the whole path when it exists, else its
// nearest existing folder with the rest appended. It is lower-cased where file names ignore case.
func (h *Handler) comparablePath(path string) string {
	resolved := filepath.Clean(path)
	rest := ""
	for {
		if linked, err := h.deps.Files.EvalSymlinks(resolved); err == nil {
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
	if h.deps.OS == "darwin" || h.deps.OS == "windows" {
		return strings.ToLower(resolved)
	}
	return resolved
}
