package real

import (
	"sort"
	"strings"
)

// localeVariableNames are the locale variables a local program receives from the user's session.
var localeVariableNames = []string{
	"LANG", "LANGUAGE", "LC_ALL", "LC_CTYPE", "LC_MESSAGES", "LC_COLLATE", "LC_NUMERIC", "LC_TIME", "LC_MONETARY", "TZ",
}

// windowsSystemVariableNames are the variables a Windows program cannot start without. They name system folders,
// never credentials.
var windowsSystemVariableNames = []string{
	"SystemRoot", "SystemDrive", "windir", "ComSpec", "PATHEXT", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "TEMP", "TMP",
	"ProgramFiles", "ProgramFiles(x86)", "ProgramData",
}

// explicitProgramEnvironment builds a local program's whole environment: the user's login PATH (the process PATH only
// when the login shell reports none, as on Windows), HOME, locale variables, the Windows system folders on Windows,
// and then the plan's own variables. No other variable of the app's environment is passed on.
func explicitProgramEnvironment(goos string, lookup func(string) (string, bool), loginPath, home string, plan map[string]string) []string {
	values := map[string]string{}
	if loginPath != "" {
		values["PATH"] = loginPath
	} else if path, ok := lookup("PATH"); ok {
		values["PATH"] = path
	}
	if home != "" {
		values["HOME"] = home
	}
	names := localeVariableNames
	if goos == "windows" {
		names = append(append([]string(nil), names...), windowsSystemVariableNames...)
	}
	for _, name := range names {
		if value, ok := lookup(name); ok {
			values[name] = value
		}
	}
	for name, value := range plan {
		if goos == "windows" {
			deleteNameWithoutCase(values, name)
		}
		values[name] = value
	}
	return sortedEnvironment(values)
}

// deleteNameWithoutCase drops every variable Windows would treat as the same name, so a plan's "Path" replaces the
// login "PATH" instead of standing next to it.
func deleteNameWithoutCase(values map[string]string, name string) {
	for existing := range values {
		if strings.EqualFold(existing, name) {
			delete(values, existing)
		}
	}
}

func sortedEnvironment(values map[string]string) []string {
	env := make([]string, 0, len(values))
	for name, value := range values {
		env = append(env, name+"="+value)
	}
	sort.Strings(env)
	return env
}
