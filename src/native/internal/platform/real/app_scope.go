package real

import (
	"strconv"
	"strings"
)

// appScopeDesktopID reads the desktop file ID from a /proc/<pid>/cgroup record whose unified path ends in an app unit,
// as systemd's desktop application naming has it: app[-<launcher>]-<ID>-<random>.scope, or
// app[-<launcher>]-<ID>[@<random>].service. A "-" inside the ID is written \x2d there, so every bare "-" separates
// parts; the ID is unescaped before it is returned. It reports false for any other cgroup.
func appScopeDesktopID(record string) (string, bool) {
	unit := lastUnifiedComponent(record)
	if !strings.HasPrefix(unit, "app-") {
		return "", false
	}
	name := strings.TrimPrefix(unit, "app-")
	var escaped string
	switch {
	case strings.HasSuffix(name, ".scope"):
		parts := strings.Split(strings.TrimSuffix(name, ".scope"), "-")
		if len(parts) < 2 {
			return "", false
		}
		escaped = parts[len(parts)-2]
	case strings.HasSuffix(name, ".service"):
		instance, _, _ := strings.Cut(strings.TrimSuffix(name, ".service"), "@")
		parts := strings.Split(instance, "-")
		escaped = parts[len(parts)-1]
	default:
		return "", false
	}
	id, ok := unescapeUnitName(escaped)
	return id, ok && id != ""
}

// lastUnifiedComponent is the last folder of the cgroup v2 path in a /proc/<pid>/cgroup record ("0::/…").
func lastUnifiedComponent(record string) string {
	for _, line := range strings.Split(record, "\n") {
		if cgroupPath, ok := strings.CutPrefix(line, "0::"); ok {
			return cgroupPath[strings.LastIndex(cgroupPath, "/")+1:]
		}
	}
	return ""
}

// unescapeUnitName reverses systemd's \xNN escaping of a unit name part.
func unescapeUnitName(escaped string) (string, bool) {
	var out strings.Builder
	for i := 0; i < len(escaped); i++ {
		if escaped[i] != '\\' {
			out.WriteByte(escaped[i])
			continue
		}
		if i+3 >= len(escaped) || escaped[i+1] != 'x' {
			return "", false
		}
		value, err := strconv.ParseUint(escaped[i+2:i+4], 16, 8)
		if err != nil {
			return "", false
		}
		out.WriteByte(byte(value))
		i += 3
	}
	return out.String(), true
}
