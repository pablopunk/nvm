// Package toolservers is the "MCP Servers" built-in: the palette surface of the user's MCP servers. The list shows one
// row per server with its status and tool count; Enter does what the server needs next (approve its program, set a
// credential, sign in, enable it) or shows its tools. The action menu enables, disables, tests, approves, edits, removes and
// manages credentials and grants. Add, paste and import go through one preview that shows exactly what will run before
// anything is saved. Credentials are typed into the host's own masked prompt (api.ActionToolServerCredential), and a
// remote server that asks for OAuth signs in through the host's browser sign-in (api.SignInToolServer); this extension
// never sees a credential or a token. The host keeps the servers, approvals and credentials behind ctx.ToolServers.
//
// Layer: ext. The package imports api, search and the standard library.
package toolservers

import (
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

// ID is the built-in's identity.
const ID = "nevermind.mcp-servers"

// CommandID is the root command that opens the server list. It doubles as the ref that opens it.
const CommandID = "mcp-servers"

// Refs of the actions the rows and views run, and the arguments they carry.
const (
	refRefresh     = "refresh-list"
	refTools       = "tools"
	refEnable      = "enable"
	refDisable     = "disable"
	refApprove     = "approve"
	refTest        = "test"
	refRemove      = "remove"
	refUseExisting = "use-existing"
	refSignOut     = "sign-out"
	refGrants      = "grants"
	refRevoke      = "revoke"
	refPreview     = "preview"
	refPreviewHeld = "preview-held"
	refSaveImport  = "save-import"
	argServer      = "server"
	argPlan        = "plan"
	argKind        = "kind"
	argName        = "name"
	argSource      = "source"
	argToken       = "token"
	argTool        = "tool"
	argCallerKind  = "callerKind"
	argCallerID    = "callerId"
	argChatID      = "chatId"
	argScope       = "scope"
	toolsLoader    = "tools:"
)

const (
	listTitle = "MCP Servers"
	scoreRoot = 12
)

// Extension is the "MCP Servers" built-in. It has no state: the host keeps the servers.
type Extension struct{}

// New returns the built-in.
func New() Extension { return Extension{} }

// Manifest identifies the built-in.
func (Extension) Manifest() api.Manifest {
	return api.Manifest{APIVersion: "1.0", Identity: api.Identity{ID: ID, Title: listTitle}}
}

// Commands lists the MCP Servers command at the root.
func (Extension) Commands(api.Context) ([]api.Command, error) {
	return []api.Command{{
		ID: CommandID, Title: listTitle, Subtitle: "Tool servers the AI can use", Icon: "server", Score: scoreRoot,
		Keywords: []string{"mcp", "model context protocol", "servers", "tools", "tool servers", "import"},
		Section:  search.KindCommands, Appearance: &api.Appearance{Foreground: api.ColorBlue}, LearnKey: "cmd:" + listTitle,
	}}, nil
}

// RunAction opens the list and runs every row and view action.
func (Extension) RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	args := in.Ref.Args
	switch in.Ref.ID {
	case CommandID:
		view, err := serverListView(ctx)
		if err != nil {
			return api.Result{}, err
		}
		return ctx.Navigation().Push(&view), nil
	case refRefresh:
		items, err := freshItems(ctx)
		if err != nil {
			return api.Result{}, err
		}
		return api.Result{Patch: &api.ViewPatch{Mode: api.PatchReplace, Items: items}}, nil
	case refTools:
		view := toolsView(args[argServer])
		return ctx.Navigation().Push(&view), nil
	case refGrants:
		return openGrants(ctx, args[argServer])
	case refRevoke:
		return revoke(ctx, args)
	case refPreview, refPreviewHeld, refSaveImport:
		return runImport(ctx, in)
	}
	if args[argServer] == "" {
		return api.Result{}, fmt.Errorf("the MCP Servers built-in has no action %q: %w", in.Ref.ID, api.ErrInvalidInput)
	}
	return runServerChange(ctx, in.Ref.ID, args)
}

// LoadItems fills the tools view of a server: it starts the server when it is not running and lists its tools.
func (Extension) LoadItems(ctx api.Context, loader string) ([]api.Item, error) {
	serverID, ok := strings.CutPrefix(loader, toolsLoader)
	if !ok || serverID == "" {
		return nil, fmt.Errorf("the MCP Servers built-in has no loader %q: %w", loader, api.ErrInvalidInput)
	}
	tools, err := ctx.ToolServers().Tools(serverID)
	if err != nil {
		return nil, err
	}
	return toolItems(serverID, tools), nil
}

// runServerChange runs one change of a server and shows the list as it is afterwards.
func runServerChange(ctx api.Context, ref string, args map[string]string) (api.Result, error) {
	servers := ctx.ToolServers()
	serverID := args[argServer]
	var err error
	var message string
	switch ref {
	case refEnable:
		err, message = servers.SetEnabled(serverID, true), "Enabled "+serverID
	case refDisable:
		err, message = servers.SetEnabled(serverID, false), "Disabled "+serverID
	case refApprove:
		err, message = servers.Approve(serverID, args[argPlan]), "Approved "+serverID
	case refUseExisting:
		err = servers.UseExistingCredential(serverID, args[argPlan], args[argKind], args[argName])
		message = "Credential bound to " + serverID
	case refRemove:
		err, message = servers.Remove(serverID), "Removed "+serverID
	case refSignOut:
		err, message = servers.SignOut(serverID), "Signed out of "+serverID
	case refTest:
		message, err = testServer(servers, serverID)
	default:
		return api.Result{}, fmt.Errorf("the MCP Servers built-in has no action %q: %w", ref, api.ErrInvalidInput)
	}
	return refreshedList(ctx, message, err)
}

// testServer runs the host's Test, which clears the failure record of a server stopped after repeated failures.
func testServer(servers api.ToolServers, serverID string) (string, error) {
	tools, err := servers.Test(serverID)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s is ready with %s", serverID, countLabel(tools, "tool")), nil
}

// refreshedList answers a change with the fresh rows and a toast: the outcome, or the refusal.
func refreshedList(ctx api.Context, message string, changeErr error) (api.Result, error) {
	items, err := freshItems(ctx)
	if err != nil {
		return api.Result{}, err
	}
	toast := &api.Toast{Message: message, Tone: "success"}
	if changeErr != nil {
		toast = &api.Toast{Message: changeErr.Error(), Tone: "error"}
	}
	return api.Result{Patch: &api.ViewPatch{Mode: api.PatchReplace, Items: items}, Toast: toast}, nil
}

func countLabel(count int, noun string) string {
	if count == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", count, noun)
}
