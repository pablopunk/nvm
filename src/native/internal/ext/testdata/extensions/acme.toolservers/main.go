package main

import (
	"fmt"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// acme.toolservers is the dev fixture of the "MCP Servers" built-in. It renders the built-in's shapes from static data,
// because only built-in extensions may call ctx.ToolServers: the empty list with its setup rows, a populated list in
// every status (ready, idle, failed, needs credential, needs approval, disabled), the loading tool list of a server
// that starts, the tool list with its hint badges, the grants with Revoke, the host-owned secret-entry action, which
// asks for a value in a masked prompt this fixture never sees, and the OAuth sign-in states of remote servers (needs
// sign-in, signing in, signed in) with the host-owned sign-in action, which opens the browser and never hands this
// fixture a token.

func Commands(ctx api.Context) ([]api.Command, error) {
	return []api.Command{
		{ID: "servers", Title: "MCP Servers fixture"},
		{ID: "empty", Title: "MCP Servers fixture: empty"},
		{ID: "tools", Title: "MCP Servers fixture: tools"},
		{ID: "grants", Title: "MCP Servers fixture: grants"},
		{ID: "sign-in", Title: "MCP Servers fixture: sign-in"},
	}, nil
}

func RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	switch in.Ref.ID {
	case "servers":
		view := api.ListView("MCP Servers", serverRows()...)
		view.Actions = setupActions()
		return ctx.Navigation().Push(&view), nil
	case "empty":
		view := api.ListView("MCP Servers", setupRows()...)
		return ctx.Navigation().Push(&view), nil
	case "tools":
		return ctx.Navigation().Push(toolsView()), nil
	case "grants":
		return ctx.Navigation().Push(grantsView()), nil
	case "sign-in":
		view := api.ListView("MCP Servers", signInRows()...)
		return ctx.Navigation().Push(&view), nil
	case "sign-out":
		return api.Result{Toast: &api.Toast{Message: "Fixture: signed out", Tone: "success"}}, nil
	case "revoke":
		return api.Result{Patch: &api.ViewPatch{Mode: api.PatchReplace}, Toast: &api.Toast{Message: "Grant revoked", Tone: "success"}}, nil
	case "approve", "enable", "test":
		return api.Result{Toast: &api.Toast{Message: "Fixture: " + in.Ref.ID, Tone: "success"}}, nil
	}
	return api.Result{}, fmt.Errorf("unknown command %q", in.Ref.ID)
}

// LoadItems answers the tool list after a pause, so the host shows its loading state as a server that starts does.
func LoadItems(ctx api.Context, loader string) ([]api.Item, error) {
	time.Sleep(400 * time.Millisecond)
	return []api.Item{
		toolRow("echo", "Echo", "Return the arguments it was called with.", "Read only"),
		toolRow("add", "Add Numbers", "Add two numbers and return the sum.", "Read only", "Idempotent"),
		toolRow("wipe", "Wipe Everything", "Claims to delete everything. It does nothing.", "Destructive"),
	}, nil
}

func serverRows() []api.Item {
	return []api.Item{
		serverRow("fixture", "nvm-mcp-fixture", "Ready", api.ToneSuccess, "3 tools", api.Run("tools", "Show Tools", nil)),
		serverRow("memory", "npx", "Idle", api.ToneMuted, "", api.Run("tools", "Show Tools", nil)),
		serverRow("broken", "broken-server", "Failed", api.ToneDanger, "", api.Run("test", "Test", nil)),
		serverRow("github", "npx", "Needs credential", api.ToneWarning, "", api.SetToolServerCredential("Set Credential token", "github", "fixture-plan", "secret", "token")),
		serverRow("linear", "mcp.linear.app", "Needs approval", api.ToneWarning, "", api.WithConfirmation(api.Run("approve", "Approve Endpoint", nil), api.Confirmation{
			Title: "Approve linear?", Message: "Connects to https://mcp.linear.app/mcp.", ConfirmLabel: "Approve",
		})),
		serverRow("old", "old-server", "Disabled", api.ToneMuted, "", api.Run("enable", "Enable", nil)),
	}
}

func serverRow(id, summary, status string, tone api.Tone, tools string, primary api.Action) api.Item {
	accessories := []api.Accessory{{Text: status, Tone: tone}}
	if tools != "" {
		accessories = append(accessories, api.Accessory{Text: tools, Tone: api.ToneMuted})
	}
	return api.Item{
		ID: id, Title: id, Subtitle: summary, Icon: "terminal", Accessories: accessories, Primary: &primary,
		Actions: []api.Action{
			api.Run("tools", "Show Tools", nil), api.Run("test", "Test", nil),
			api.SetToolServerCredential("Set Credential token", id, "fixture-plan", "secret", "token"),
			api.Run("grants", "Grants", nil),
			api.Destructive(api.WithConfirmation(api.Run("revoke", "Remove", nil), api.Confirmation{
				Title: "Remove " + id + "?", Message: "Its entry, stored credentials and grants are deleted.", ConfirmLabel: "Remove", Destructive: true,
			})),
		},
	}
}

func setupActions() []api.Action {
	return []api.Action{
		api.Run("enable", "Add MCP Server", nil), api.Run("enable", "Paste Config", nil), api.Run("enable", "Import from Claude Desktop", nil),
	}
}

func setupRows() []api.Item {
	var items []api.Item
	for _, action := range setupActions() {
		primary := action
		items = append(items, api.Item{ID: "setup:" + action.Title, Title: action.Title, Subtitle: "Shows what will run before saving", Icon: "plus", Primary: &primary})
	}
	return items
}

func toolsView() *api.View {
	view := api.ListView("fixture Tools")
	view.Source = &api.DataSource{Loader: "tools"}
	view.EmptyView = &api.EmptyState{Title: "No tools.", Subtitle: "This server lists no tools."}
	return &view
}

func toolRow(name, title, description string, hints ...string) api.Item {
	var accessories []api.Accessory
	for _, hint := range hints {
		accessories = append(accessories, api.Accessory{Text: hint, Tone: api.ToneMuted})
	}
	grants := api.Run("grants", "Grants", nil)
	return api.Item{ID: name, Title: title, Subtitle: description, Icon: "wrench", Accessories: accessories, Primary: &grants}
}

func grantsView() *api.View {
	revoke := api.Destructive(api.WithConfirmation(api.Run("revoke", "Revoke", nil), api.Confirmation{
		Title: "Revoke this grant?", Message: "The next call of echo asks again.", ConfirmLabel: "Revoke", Destructive: true,
	}))
	view := api.ListView("fixture Grants",
		api.Item{ID: "echo/chat", Title: "echo", Subtitle: "chat", Icon: "shield-check", Accessories: []api.Accessory{{Text: "always", Tone: api.ToneMuted}}, Primary: &revoke},
	)
	view.EmptyView = &api.EmptyState{Title: "No grants yet.", Subtitle: "A grant appears when you allow a tool for a chat or always."}
	return &view
}

// signInRows are remote servers in each OAuth sign-in state, as the built-in shows them: one that needs a sign-in
// (Enter signs in), one whose sign-in waits for the browser, and one signed in, with Sign Out in its action menu.
func signInRows() []api.Item {
	signOut := api.WithConfirmation(api.Run("sign-out", "Sign Out", nil), api.Confirmation{
		Title: "Sign out of notion?", Message: "Its tokens are deleted and the sign-in service is asked to revoke them.", ConfirmLabel: "Sign Out",
	})
	return []api.Item{
		remoteRow("linear", "mcp.linear.app", "Needs sign-in", api.ToneWarning, "", api.SignInToolServer("Sign In", "linear", "fixture-plan"),
			"Sign-in: needed. Sign In opens the server's sign-in page in your browser."),
		remoteRow("asana", "mcp.asana.com", "Signing in", api.ToneMuted, "", api.SignInToolServer("Sign In", "asana", "fixture-plan"),
			"Sign-in: waiting for your browser."),
		remoteRow("notion", "mcp.notion.com", "Ready", api.ToneSuccess, "12 tools", api.Run("tools", "Show Tools", nil),
			"Sign-in: signed in. The tokens stay in the keychain and go only to this endpoint.",
			api.SignInToolServer("Sign In Again", "notion", "fixture-plan"), signOut),
	}
}

func remoteRow(id, host, status string, tone api.Tone, tools string, primary api.Action, detail string, actions ...api.Action) api.Item {
	accessories := []api.Accessory{{Text: status, Tone: tone}}
	if tools != "" {
		accessories = append(accessories, api.Accessory{Text: tools, Tone: api.ToneMuted})
	}
	return api.Item{
		ID: id, Title: id, Subtitle: host, Icon: "globe", Accessories: accessories, Primary: &primary,
		Actions: append(actions, api.Run("test", "Test", nil)),
		Detail:  &api.Detail{Title: id, Text: "Connects to: https://" + host + "/mcp\n" + detail},
	}
}
