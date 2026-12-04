package main

import (
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// acme.mcptools is the dev fixture of ctx.MCPTools and the host-owned request-access action. "MCP tools fixture" lists
// every tool of the user's MCP servers from the host after paint, each with its grant: a granted tool runs on Enter and
// shows its answer, another asks the user for access in the host's own question. "add 2 and 3" calls the fixture
// server's add tool directly and shows the refusal until the user allowed it; "allow add" shows one row that asks for
// that access when the user chooses it, so the rig drives both from the root. "states" and "empty" render the row shapes from static data: granted, not granted,
// unavailable, a failed server, and the empty list.

const (
	fixtureServer = "fixture"
	fixtureTool   = "add"
)

func Commands(ctx api.Context) ([]api.Command, error) {
	return []api.Command{
		{ID: "tools", Title: "MCP tools fixture"},
		{ID: "add", Title: "MCP tools fixture: add 2 and 3"},
		{ID: "allow-add", Title: "MCP tools fixture: allow add"},
		{ID: "states", Title: "MCP tools fixture: states"},
		{ID: "empty", Title: "MCP tools fixture: empty"},
	}, nil
}

func RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	switch in.Ref.ID {
	case "tools":
		view := api.ListView("MCP Tools")
		view.Source = &api.DataSource{Loader: "tools"}
		view.EmptyView = emptyState()
		return ctx.Navigation().Push(&view), nil
	case "add":
		return callView(ctx, fixtureServer, fixtureTool), nil
	case "allow-add":
		ask := api.RequestMCPToolAccess("Ask for Access", fixtureServer, fixtureTool)
		view := api.ListView("Allow add", api.Item{ID: "ask", Title: "Ask for access to add", Subtitle: "From the MCP server " + fixtureServer, Icon: "shield-check", Primary: &ask})
		return ctx.Navigation().Push(&view), nil
	case "call":
		return callView(ctx, in.Ref.Args["server"], in.Ref.Args["tool"]), nil
	case "states":
		view := api.ListView("MCP Tools", stateRows()...)
		view.EmptyView = emptyState()
		return ctx.Navigation().Push(&view), nil
	case "empty":
		view := api.ListView("MCP Tools")
		view.EmptyView = emptyState()
		return ctx.Navigation().Push(&view), nil
	}
	return api.Result{}, fmt.Errorf("unknown command %q", in.Ref.ID)
}

// LoadItems lists every server's tools. A server whose tools cannot be listed shows the host's reason on its row.
func LoadItems(ctx api.Context, loader string) ([]api.Item, error) {
	servers, err := ctx.MCPTools().List()
	if err != nil {
		return nil, err
	}
	var items []api.Item
	for _, server := range servers {
		tools, err := ctx.MCPTools().Tools(server.ID)
		if err != nil {
			items = append(items, failedServerRow(server.ID, err.Error()))
			continue
		}
		for _, tool := range tools {
			items = append(items, toolRow(server.ID, tool))
		}
	}
	return items, nil
}

// callView runs one tool and shows its answer, or the host's refusal in its own words.
func callView(ctx api.Context, server, tool string) api.Result {
	result, err := ctx.MCPTools().Call(server, tool, argumentsFor(tool))
	if err != nil {
		view := api.ErrorView("Not allowed", err.Error())
		return ctx.Navigation().Push(&view)
	}
	title := "Answer of " + tool
	if result.IsError {
		title = tool + " failed"
	}
	view := api.PreviewView(title, "**"+title+"**\n\n"+result.Text)
	return ctx.Navigation().Push(&view)
}

func argumentsFor(tool string) map[string]any {
	if tool == fixtureTool {
		return map[string]any{"a": 2, "b": 3}
	}
	return map[string]any{}
}

func toolRow(server string, tool api.MCPTool) api.Item {
	title := tool.Title
	if title == "" {
		title = tool.Name
	}
	row := api.Item{ID: server + "/" + tool.Name, Title: title, Subtitle: server + ": " + tool.Description, Icon: "wrench"}
	switch {
	case tool.Unavailable != "":
		row.Accessories = []api.Accessory{{Text: "Unavailable", Tone: api.ToneMuted}}
		row.Disabled = true
	case tool.Granted:
		run := api.Run("call", "Run "+tool.Name, map[string]string{"server": server, "tool": tool.Name})
		row.Accessories = []api.Accessory{{Text: "Allowed", Tone: api.ToneSuccess}}
		row.Primary = &run
	default:
		ask := api.RequestMCPToolAccess("Ask for Access", server, tool.Name)
		row.Accessories = []api.Accessory{{Text: "Not allowed", Tone: api.ToneWarning}}
		row.Primary = &ask
	}
	return row
}

func failedServerRow(server, reason string) api.Item {
	return api.Item{ID: server, Title: server, Subtitle: reason, Icon: "triangle-alert", Accessories: []api.Accessory{{Text: "Failed", Tone: api.ToneDanger}}, Disabled: true}
}

func stateRows() []api.Item {
	return []api.Item{
		toolRow(fixtureServer, api.MCPTool{Name: "add", Title: "Add Numbers", Description: "Add two numbers and return the sum.", Granted: true}),
		toolRow(fixtureServer, api.MCPTool{Name: "echo", Title: "Echo", Description: "Return the arguments it was called with."}),
		toolRow(fixtureServer, api.MCPTool{Name: "huge", Description: "A schema too large to check.", Unavailable: "the input schema is over 64 KiB"}),
		failedServerRow("broken", "the server exited before it listed its tools"),
	}
}

func emptyState() *api.EmptyState {
	return &api.EmptyState{Title: "No MCP tools.", Subtitle: "Add a server in MCP Servers, then ask for its tools here."}
}
