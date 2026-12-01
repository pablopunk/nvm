package tools

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// launchGrant lets the one launch the user's typed message asks for run without a second question. It covers exactly
// the normalized web address or the one installed app the message names, and only once.
type launchGrant struct {
	request launchRequest
	shell   platform.Shell

	mu    sync.Mutex
	spent bool
}

// LaunchGrantFor is the waiver of a turn that answers message, a message the user typed into the composer for this turn.
// The chat calls it only for such a message; a replayed, seeded or pasted message never reaches it.
func (s Set) LaunchGrantFor(message string) agent.Waiver {
	request, ok := launchRequestIn(message)
	if !ok {
		return noLaunchGrant{}
	}
	return &launchGrant{request: request, shell: s.shell}
}

// Waive lets the call through when it opens exactly the granted target and the grant is not yet spent. It returns the
// tool bound to what it checked: an app launch opens the app record it resolved, without looking the name up again.
func (g *launchGrant) Waive(call backend.ToolCall, tool agent.Tool) (agent.Tool, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.spent {
		return tool, false
	}
	bound, ok := g.bind(tool, json.RawMessage(normalizedArguments(call.Function.Arguments)))
	g.spent = ok
	return bound, ok
}

func (g *launchGrant) bind(tool agent.Tool, args json.RawMessage) (agent.Tool, bool) {
	switch {
	case tool.Name == "open_url" && g.request.url != nil:
		var in linkArgs
		if json.Unmarshal(args, &in) != nil {
			return tool, false
		}
		address, ok := normalizedWebAddress(in.URL)
		return tool, ok && address == *g.request.url
	case tool.Name == "open_app" && g.request.app != "":
		var in appName
		if json.Unmarshal(args, &in) != nil {
			return tool, false
		}
		app, ok := g.sameInstalledApp(in.Name)
		if !ok {
			return tool, false
		}
		tool.Run = g.launchResolved(app)
		return tool, true
	}
	return tool, false
}

// sameInstalledApp is the one installed app both the message and the call name exactly, from one read of the app
// list. A name several apps share, or one only part of an app's name, grants nothing.
func (g *launchGrant) sameInstalledApp(callName string) (platform.App, bool) {
	apps, err := g.shell.InstalledApps()
	if err != nil {
		return platform.App{}, false
	}
	requested, ok := onlyAppNamed(apps, g.request.app)
	if !ok {
		return platform.App{}, false
	}
	called, ok := onlyAppNamed(apps, callName)
	return requested, ok && called.Path == requested.Path
}

func (g *launchGrant) launchResolved(app platform.App) agent.RunFunc {
	return func(context.Context, json.RawMessage) (agent.Result, error) {
		return launchApp(g.shell, app)
	}
}

// onlyAppNamed is the one installed app whose name equals name, ignoring case, surrounding spaces and a trailing ".app".
func onlyAppNamed(apps []platform.App, name string) (platform.App, bool) {
	wanted := appNameKey(name)
	var found []platform.App
	for _, app := range apps {
		if appNameKey(app.Name) == wanted {
			found = append(found, app)
		}
	}
	if len(found) != 1 {
		return platform.App{}, false
	}
	return found[0], true
}

func appNameKey(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	return strings.TrimSpace(strings.TrimSuffix(lower, ".app"))
}

// noLaunchGrant is the waiver of a message that asks to open nothing in plain words.
type noLaunchGrant struct{}

func (noLaunchGrant) Waive(_ backend.ToolCall, tool agent.Tool) (agent.Tool, bool) {
	return tool, false
}
