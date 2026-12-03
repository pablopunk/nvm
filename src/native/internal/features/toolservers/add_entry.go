package toolservers

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

// packageRunners are the commands whose first positional argument names the package a server comes from.
var packageRunners = map[string]bool{"npx": true, "uvx": true, "bunx": true, "pnpx": true}

// AddedServerJSON turns what the user typed in "Add MCP server" into a pasted config of one server: an http(s) URL is
// a remote server, anything else is a command line split on spaces. The result goes through the import preview, so the
// user sees what will run before anything is saved.
func AddedServerJSON(typed string) ([]byte, error) {
	fields := strings.Fields(typed)
	if len(fields) == 0 {
		return nil, fmt.Errorf("%w: type a command or an https URL", ErrInvalidConfig)
	}
	var key string
	entry := map[string]any{}
	if parsed, err := url.Parse(fields[0]); err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != "" {
		if len(fields) > 1 {
			return nil, fmt.Errorf("%w: a URL takes no arguments", ErrInvalidConfig)
		}
		key = parsed.Hostname()
		entry["type"], entry["url"] = "http", fields[0]
	} else {
		key = commandServerName(fields)
		entry["command"] = fields[0]
		if len(fields) > 1 {
			entry["args"] = fields[1:]
		}
	}
	return json.Marshal(map[string]any{serversKey: map[string]any{key: entry}})
}

// commandServerName names a server after its package for a package runner, or after its executable.
func commandServerName(fields []string) string {
	name := filepath.Base(fields[0])
	if packageRunners[strings.TrimSuffix(name, filepath.Ext(name))] {
		if positional := firstPositional(fields[1:]); positional != "" {
			name = positional
		}
	}
	name = strings.TrimPrefix(name, "@")
	if at := strings.LastIndex(name, "@"); at > 0 {
		name = name[:at]
	}
	if slash := strings.LastIndex(name, "/"); slash >= 0 {
		name = name[slash+1:]
	}
	return strings.TrimSuffix(name, filepath.Ext(name))
}
