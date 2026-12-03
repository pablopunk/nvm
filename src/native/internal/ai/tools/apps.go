package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// maxListedApps bounds the app list a result carries.
const maxListedApps = 50

// appTools is the app tools over the host's desktop.apps operations, the ones extensions call. Opening an app acts
// outside Nevermind, so the user allows each one.
type appTools struct {
	deps Deps
}

func (a appTools) list() agent.Tool {
	return agent.Tool{
		Name:        "list_apps",
		Description: "List the apps installed on this computer, optionally only those whose name contains a text.",
		Label:       "Listing apps",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"query":{"type":"string","maxLength":100}},"additionalProperties":false}`),
		Summarize: func(args json.RawMessage) string {
			var in appQuery
			_ = json.Unmarshal(args, &in)
			return in.Query
		},
		Run: a.runList,
	}
}

type appQuery struct {
	Query string `json:"query"`
}

func (a appTools) runList(ctx context.Context, args json.RawMessage) (agent.Result, error) {
	var in appQuery
	if err := decodeArgs(args, &in); err != nil {
		return agent.Result{}, err
	}
	apps, err := a.installed(ctx, in.Query)
	if err != nil {
		return agent.Result{}, err
	}
	var lines []string
	for _, app := range apps {
		lines = append(lines, agent.VisiblePayload(app.Name))
		if len(lines) == maxListedApps {
			break
		}
	}
	if len(lines) == 0 {
		return agent.Result{Text: "No installed app matches.", Outcome: "No apps"}, nil
	}
	return agent.Result{Text: strings.Join(lines, "\n"), Outcome: fmt.Sprintf("%d apps", len(lines))}, nil
}

// installed is the host's list of installed apps, or its search when query is set: the desktop.apps operations an
// extension's Apps().List and Apps().Search call.
func (a appTools) installed(ctx context.Context, query string) ([]api.App, error) {
	var apps []api.App
	if query == "" {
		err := callHost(ctx, a.deps.Host, protocol.ServiceDesktopApps, protocol.OpList, nil, &apps)
		return apps, err
	}
	err := callHost(ctx, a.deps.Host, protocol.ServiceDesktopApps, protocol.OpSearch, protocol.QueryArgs{Query: query}, &apps)
	return apps, err
}

func (a appTools) open() agent.Tool {
	return agent.Tool{
		Name:        "open_app",
		Description: "Open an installed app by its name, or bring it forward when it is running.",
		Label:       "Opening an app",
		Schema:      json.RawMessage(schemaRequiredString("name", 1, 200)),
		Confirm:     true,
		Summarize: func(args json.RawMessage) string {
			var in appName
			_ = json.Unmarshal(args, &in)
			return agent.VisiblePayload(in.Name)
		},
		Prepare: a.prepareOpen,
		Run:     a.runOpen,
	}
}

type appName struct {
	Name string `json:"name"`
}

// prepareOpen resolves the call's name to one installed app before the user is asked: the question names that app and
// where it is, the user's refusal covers that app, and the allowed call opens that same record.
func (a appTools) prepareOpen(ctx context.Context, args json.RawMessage) (agent.Prepared, error) {
	app, err := a.resolve(ctx, args)
	if err != nil {
		return agent.Prepared{}, err
	}
	return agent.Prepared{
		Input:  agent.VisiblePayload(app.Name) + " (" + agent.VisiblePayload(app.Path) + ")",
		Target: "app|" + app.Path,
		Run:    a.launchResolved(app),
	}, nil
}

// launchResolved is the run that opens exactly app, the record a call resolved to.
func (a appTools) launchResolved(app api.App) agent.RunFunc {
	return func(ctx context.Context, _ json.RawMessage) (agent.Result, error) {
		return a.launch(ctx, app)
	}
}

func (a appTools) runOpen(ctx context.Context, args json.RawMessage) (agent.Result, error) {
	app, err := a.resolve(ctx, args)
	if err != nil {
		return agent.Result{}, err
	}
	return a.launch(ctx, app)
}

// resolve is the one installed app the call's name names.
func (a appTools) resolve(ctx context.Context, args json.RawMessage) (api.App, error) {
	var in appName
	if err := decodeArgs(args, &in); err != nil {
		return api.App{}, err
	}
	apps, err := a.installed(ctx, "")
	if err != nil {
		return api.App{}, err
	}
	return matchApp(apps, in.Name)
}

// launch opens the app record a call resolved to through the desktop.apps launch operation an extension's
// Apps().Launch calls, which checks again that the index lists the app and admits the desktop effect. A turn stopped
// while it waited never reaches the host.
func (a appTools) launch(ctx context.Context, app api.App) (agent.Result, error) {
	if err := ctx.Err(); err != nil {
		return agent.Result{}, err
	}
	if err := callHost(ctx, a.deps.Host, protocol.ServiceDesktopApps, protocol.OpLaunch, protocol.PathArgs{Path: app.Path}, nil); err != nil {
		return agent.Result{}, err
	}
	return agent.Result{Text: "Opened " + app.Name + ".", Outcome: "Opened " + app.Name}, nil
}

// matchApp returns the one app whose name equals name, ignoring case, surrounding spaces and a trailing ".app", or else
// the one app whose name contains it. A name several apps share, exactly or in part, is refused, so the model asks for
// the exact app instead of opening a guess.
func matchApp(apps []api.App, name string) (api.App, error) {
	wanted := appNameKey(name)
	var exact, partial []api.App
	for _, app := range apps {
		key := appNameKey(app.Name)
		switch {
		case key == wanted:
			exact = append(exact, app)
		case strings.Contains(key, wanted):
			partial = append(partial, app)
		}
	}
	matches := exact
	if len(matches) == 0 {
		matches = partial
	}
	switch len(matches) {
	case 0:
		return api.App{}, fmt.Errorf("no installed app is called %q", clip(name, 80))
	case 1:
		return matches[0], nil
	}
	return api.App{}, errors.New("more than one app matches; ask for the exact name")
}

// appNameKey is an app name as matching reads it: lower case, without surrounding spaces or a trailing ".app".
func appNameKey(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	return strings.TrimSpace(strings.TrimSuffix(lower, ".app"))
}
