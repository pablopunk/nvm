package tools

import (
	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ai/guard"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// Deps is what the tools run on. Home bounds every path: the tools see the home folder and nothing outside it, and
// the guard refuses credential locations inside it. Canonicalize resolves symbolic links, as the guard needs.
type Deps struct {
	Home      string
	FS        platform.FS
	Shell     platform.Shell
	Clipboard platform.Clipboard
	// Host answers the Extension API's host operations under HostManifest, the same operations extensions call. The
	// app tools reach installed apps only through it, and are offered only when it is set.
	Host HostOperations
	// Selection is the selected text of the app the palette opened over, or nil where this computer
	// cannot read it; read_selection is offered only when it is set.
	Selection Selection
	// Screen is the text of the window the palette opened over, or nil where this computer cannot read it; read_screen
	// is offered only when it is set.
	Screen Screen
	// ToolServers is the MCP servers host, or nil where it cannot open; the MCP tools are offered only when it is set.
	ToolServers ToolServerHost
	// ToolServerManager lists and changes the MCP servers, or is nil where the host cannot open; the management tools
	// are offered only when it is set.
	ToolServerManager ToolServerManager
	Canonicalize      func(path string) (string, error)
	// Extra are tools built elsewhere that the conversation offers after the standard ones, such as run_program.
	Extra []agent.Tool
}

// Set is the conversation's tools with the policy every call passes before it runs.
type Set struct {
	Tools  *agent.Registry
	Policy agent.Policy
}

// Standard returns the conversation's tools over deps.
func Standard(deps Deps) (Set, error) {
	pathGuard := guard.New(guard.Config{Home: deps.Home, Roots: []string{deps.Home}}, deps.Canonicalize)
	registry, err := agent.NewRegistry(allTools(deps, pathGuard)...)
	if err != nil {
		return Set{}, err
	}
	return Set{Tools: registry, Policy: pathPolicy{guard: pathGuard, home: deps.Home}}, nil
}

// allTools lists every tool the conversation offers, in the order the model sees them.
func allTools(deps Deps, pathGuard *guard.Guard) []agent.Tool {
	files := fileTools{deps: deps, guard: pathGuard}
	standard := []agent.Tool{
		files.search(),
		files.read(),
		files.list(),
	}
	if deps.Host != nil {
		standard = append(standard, appTools{deps: deps}.list(), appTools{deps: deps}.open())
	}
	standard = append(standard,
		linkTools{deps: deps}.open(),
		clipboardTools{deps: deps}.read(),
		clipboardTools{deps: deps}.copy(),
	)
	if deps.Selection != nil {
		standard = append(standard, selectionTools{selection: deps.Selection}.read())
	}
	if deps.Screen != nil {
		standard = append(standard, screenTools{screen: deps.Screen}.read())
	}
	if deps.ToolServers != nil {
		standard = append(standard, newMCPTools(deps.ToolServers).all()...)
	}
	if deps.ToolServerManager != nil {
		standard = append(standard, mcpManageTools{host: deps.ToolServerManager}.all()...)
	}
	return append(standard, deps.Extra...)
}
