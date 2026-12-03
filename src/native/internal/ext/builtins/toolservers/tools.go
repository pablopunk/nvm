package toolservers

import (
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// toolsView lists a server's tools. The host starts the server when it is not running, so the view loads after paint.
func toolsView(serverID string) api.View {
	view := api.ListView(serverID + " Tools")
	view.Placeholder = "Search Tools"
	view.Source = &api.DataSource{Loader: toolsLoader + serverID}
	view.EmptyView = &api.EmptyState{Title: "No tools.", Subtitle: "This server lists no tools."}
	view.Actions = []api.Action{withIcon(api.Run(refGrants, "Grants", map[string]string{argServer: serverID}), "shield-check")}
	return view
}

// toolItems are one row per tool: its title, description and the server's own hints as plain badges, which never
// allow a call. A tool the host cannot offer says why.
func toolItems(serverID string, tools []api.ToolServerTool) []api.Item {
	items := make([]api.Item, 0, len(tools))
	grants := withIcon(api.Run(refGrants, "Grants", map[string]string{argServer: serverID}), "shield-check")
	for _, tool := range tools {
		title := tool.Title
		if title == "" {
			title = tool.Name
		}
		var accessories []api.Accessory
		for _, word := range tool.Annotations {
			accessories = append(accessories, api.Accessory{Text: word, Tone: api.ToneMuted})
		}
		if tool.Grants > 0 {
			accessories = append(accessories, api.Accessory{Text: countLabel(tool.Grants, "grant"), Tone: api.ToneAccent})
		}
		if tool.Unavailable != "" {
			accessories = append(accessories, api.Accessory{Text: "Unavailable", Tone: api.ToneDanger, Tooltip: tool.Unavailable})
		}
		primary := grants
		items = append(items, api.Item{
			ID: tool.Name, Title: title, Subtitle: oneLine(tool.Description), Icon: "wrench", Accessories: accessories,
			Keywords: []string{tool.Name}, Primary: &primary,
			Actions: []api.Action{api.CopyText("Copy Tool Name", tool.Name, false)},
			Detail:  &api.Detail{Title: tool.Name, Text: toolDetail(tool)},
		})
	}
	return items
}

func toolDetail(tool api.ToolServerTool) string {
	lines := []string{tool.Description}
	if len(tool.Annotations) > 0 {
		lines = append(lines, "Server hints: "+strings.Join(tool.Annotations, ", "))
	}
	if tool.Unavailable != "" {
		lines = append(lines, "Unavailable: "+tool.Unavailable)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

const titleRunes = 120

func oneLine(text string) string {
	line := strings.Join(strings.Fields(text), " ")
	if runes := []rune(line); len(runes) > titleRunes {
		return string(runes[:titleRunes]) + "…"
	}
	return line
}

// openGrants lists who may use which tool of a server, each with Revoke.
func openGrants(ctx api.Context, serverID string) (api.Result, error) {
	items, err := grantItems(ctx, serverID)
	if err != nil {
		return api.Result{}, err
	}
	view := api.ListView(serverID+" Grants", items...)
	view.Placeholder = "Search Grants"
	view.EmptyView = &api.EmptyState{Title: "No grants yet.", Subtitle: "A grant appears when you allow a tool for a chat or always."}
	return ctx.Navigation().Push(&view), nil
}

func grantItems(ctx api.Context, serverID string) ([]api.Item, error) {
	grants, err := ctx.ToolServers().Grants(serverID)
	if err != nil {
		return nil, err
	}
	items := make([]api.Item, 0, len(grants))
	for _, grant := range grants {
		args := map[string]string{
			argServer: serverID, argTool: grant.Tool, argCallerKind: grant.CallerKind, argCallerID: grant.CallerID,
			argChatID: grant.ChatID, argScope: grant.Scope,
		}
		revoke := api.Destructive(api.WithConfirmation(api.Run(refRevoke, "Revoke", args), api.Confirmation{
			Title: "Revoke this grant?", Message: "The next call of " + grant.Tool + " asks again.", ConfirmLabel: "Revoke", Destructive: true,
		}))
		caller := strings.TrimSpace(grant.CallerKind + " " + grant.CallerID)
		items = append(items, api.Item{
			ID:    strings.Join([]string{grant.Tool, grant.CallerKind, grant.CallerID, grant.ChatID, grant.Scope}, "/"),
			Title: grant.Tool, Subtitle: caller, Icon: "shield-check",
			Accessories: []api.Accessory{{Text: grant.Scope, Tone: api.ToneMuted}}, Primary: &revoke,
		})
	}
	return items, nil
}

func revoke(ctx api.Context, args map[string]string) (api.Result, error) {
	serverID := args[argServer]
	grant := api.ToolServerGrant{
		Tool: args[argTool], CallerKind: args[argCallerKind], CallerID: args[argCallerID], ChatID: args[argChatID],
		Scope: args[argScope],
	}
	if err := ctx.ToolServers().RevokeGrant(serverID, grant); err != nil {
		return api.Result{}, err
	}
	items, err := grantItems(ctx, serverID)
	if err != nil {
		return api.Result{}, err
	}
	return api.Result{Patch: &api.ViewPatch{Mode: api.PatchReplace, Items: items}, Toast: &api.Toast{Message: "Grant revoked", Tone: "success"}}, nil
}
