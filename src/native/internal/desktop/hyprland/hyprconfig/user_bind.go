package hyprconfig

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Bounds of the search through the user's Lua config: how many entries it visits and how large a file it reads.
const (
	maxConfigEntries  = 500
	maxConfigFileSize = 1 << 20
	// bindStatementLines is how many lines above the command a bind call may name its keys on.
	bindStatementLines = 3
)

// UserBindRunsAction reports whether the user's own config binds a key to "nevermind run <actionID>", in a bind the
// compositor has loaded. The binds of Nevermind's module are not the user's. Hyprland reports the command of a classic
// bind but not of a Lua one, so a Lua bind counts when the config has a call with that command and the compositor lists
// a Lua bind on the call's key. It only reads, and it reports false when the compositor cannot be asked.
func UserBindRunsAction(ctx context.Context, env Env, s Session, actionID string) bool {
	theirs, ok := compositorBinds(ctx, env, s)
	if !ok {
		return false
	}
	if previous, existed, err := readOptional(s.ModulePath); s.ModulePath != "" && err == nil && existed && ownedModule(previous) {
		theirs = withoutOwnBinds(theirs, moduleBinds(s.Format, previous))
	}
	runsAction := runActionPattern(actionID)
	var opaque []compositorBind
	for _, bind := range theirs {
		switch {
		case bind.Dispatcher == "exec" && runsAction.MatchString(bind.Arg):
			return true
		case isLuaBind(bind):
			opaque = append(opaque, bind)
		}
	}
	if len(opaque) == 0 || s.Entry == "" {
		return false
	}
	for _, keys := range luaKeysRunning(filepath.Dir(s.Entry), s.ModulePath, runsAction) {
		if slices.ContainsFunc(opaque, keys.matches) {
			return true
		}
	}
	return false
}

// runActionPattern matches a command line that runs actionID through Nevermind's command line.
func runActionPattern(actionID string) *regexp.Regexp {
	return regexp.MustCompile(`(?:^|\s)run\s+["']?` + regexp.QuoteMeta(actionID) + `(?:["'\s]|$)`)
}

// isLuaBind reports whether a bind came from a Lua config: a dispatcher object or a Lua function.
func isLuaBind(bind compositorBind) bool {
	return strings.HasPrefix(bind.Dispatcher, luaDispatcherPrefix) || strings.HasPrefix(bind.Dispatcher, "function")
}

// luaKeys are the keys a string of a Lua bind call names. The call may add modifiers from a variable, as in
// mainMod .. " + space", so partial keys match a bind that holds more modifiers than the string says.
type luaKeys struct {
	modmask int
	key     string
	partial bool
}

func (k luaKeys) matches(bind compositorBind) bool {
	if !strings.EqualFold(bind.Key, k.key) {
		return false
	}
	if k.partial {
		return bind.Modmask&k.modmask == k.modmask
	}
	return bind.Modmask == k.modmask
}

// luaModifierMasks are the modifier names Hyprland reads in a key string, with their bits in "hyprctl binds -j".
var luaModifierMasks = map[string]int{
	"SHIFT": 1, "CTRL": 4, "CONTROL": 4, "ALT": 8, "MOD1": 8,
	"SUPER": 64, "WIN": 64, "LOGO": 64, "META": 64, "MOD4": 64,
}

// parseLuaKeys reads a key string such as "ALT + SPACE". A string that starts with "+" or names no modifier is partial.
func parseLuaKeys(text string) (luaKeys, bool) {
	parts := strings.Split(text, "+")
	keys := luaKeys{key: strings.TrimSpace(parts[len(parts)-1]), partial: len(parts) == 1}
	if keys.key == "" || strings.ContainsAny(keys.key, " \t") {
		return luaKeys{}, false
	}
	for i, part := range parts[:len(parts)-1] {
		name := strings.ToUpper(strings.TrimSpace(part))
		if name == "" && i == 0 {
			keys.partial = true
			continue
		}
		mask, ok := luaModifierMasks[name]
		if !ok {
			return luaKeys{}, false
		}
		keys.modmask |= mask
	}
	return keys, true
}

// luaKeysRunning lists the key strings of the calls in dir's Lua files whose command runsAction matches. It skips the
// module Nevermind writes. A folder or file that cannot be read adds nothing.
func luaKeysRunning(dir, modulePath string, runsAction *regexp.Regexp) []luaKeys {
	// A dotfiles manager may link the whole folder, and a walk does not enter a link.
	root, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil
	}
	var found []luaKeys
	visited := 0
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		visited++
		switch {
		case visited > maxConfigEntries:
			return filepath.SkipAll
		case err != nil:
			return nil
		case entry.IsDir() && path != root && strings.HasPrefix(entry.Name(), "."):
			return filepath.SkipDir
		case entry.IsDir() || filepath.Ext(path) != ".lua" || path == filepath.Join(root, filepath.Base(modulePath)):
			return nil
		}
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Size() > maxConfigFileSize {
			return nil
		}
		if source, err := os.ReadFile(path); err == nil {
			found = append(found, keysOfCallsRunning(string(source), runsAction)...)
		}
		return nil
	})
	return found
}

// keysOfCallsRunning lists the key strings beside each matching command: those on its own line, or else on the nearest
// line above it that has any.
func keysOfCallsRunning(source string, runsAction *regexp.Regexp) []luaKeys {
	var found []luaKeys
	lines := strings.Split(source, "\n")
	for at, line := range lines {
		if !slices.ContainsFunc(luaStrings(line), runsAction.MatchString) {
			continue
		}
		for above := at; above >= 0 && above >= at-bindStatementLines; above-- {
			if keys := keysIn(luaStrings(lines[above])); len(keys) > 0 {
				found = append(found, keys...)
				break
			}
		}
	}
	return found
}

func keysIn(texts []string) []luaKeys {
	var found []luaKeys
	for _, text := range texts {
		if keys, ok := parseLuaKeys(text); ok {
			found = append(found, keys)
		}
	}
	return found
}

// luaStrings are the quoted strings of one line of Lua, up to its comment.
func luaStrings(line string) []string {
	var found []string
	for i := 0; i < len(line); i++ {
		switch {
		case strings.HasPrefix(line[i:], "--"):
			return found
		case line[i] == '"' || line[i] == '\'':
			quote, start := line[i], i+1
			for i++; i < len(line) && line[i] != quote; i++ {
				if line[i] == '\\' {
					i++
				}
			}
			found = append(found, line[start:min(i, len(line))])
		}
	}
	return found
}
