package toolservers

import (
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// serverActions are a server's actions, the one Enter runs first: what the server needs next, else its tools.
func serverActions(server api.ToolServer) []api.Action {
	args := map[string]string{argServer: server.ID}
	showTools := withIcon(api.Run(refTools, "Show Tools", args), "wrench")
	var actions []api.Action
	if next, ok := nextStep(server); ok {
		actions = append(actions, next)
	}
	actions = append(actions, showTools, enableToggle(server), withIcon(api.Run(refTest, "Test", args), "activity"))
	if needsApproval(server) {
		actions = append(actions, approveAction(server))
	}
	actions = append(actions, credentialActions(server)...)
	actions = append(actions,
		withIcon(api.Run(refEdit, "Edit JSON", args), "file-json"),
		withIcon(api.Run(refGrants, "Grants", args), "shield-check"),
		removeAction(server),
	)
	return dedupeTitles(actions)
}

// nextStep is the action a server needs before it can run, if any.
func nextStep(server api.ToolServer) (api.Action, bool) {
	switch server.Status {
	case api.ToolServerNeedsApproval, api.ToolServerChanged:
		return approveAction(server), true
	case api.ToolServerDisabled:
		return enableToggle(server), true
	case api.ToolServerNeedsCredential, api.ToolServerNeedsBinding:
		for _, slot := range server.Credentials {
			if slot.State != "set" {
				return credentialAction(server.ID, slot), true
			}
		}
	}
	return api.Action{}, false
}

func needsApproval(server api.ToolServer) bool {
	return server.Status == api.ToolServerNeedsApproval || server.Status == api.ToolServerChanged
}

// approveAction asks with the exact program or endpoint the host computed, then approves it.
func approveAction(server api.ToolServer) api.Action {
	message := "Runs " + strings.TrimSpace(server.Program+" "+strings.Join(server.Args, " ")) + "."
	if server.StandingGrant {
		message += " " + standingGrantWarning
	}
	title := "Approve Program"
	if server.Transport == "http" {
		title, message = "Approve Endpoint", "Connects to "+server.Program+"."
	}
	action := api.Run(refApprove, title, map[string]string{argServer: server.ID})
	return withIcon(api.WithConfirmation(action, api.Confirmation{
		Title: "Approve " + server.ID + "?", Message: message, ConfirmLabel: "Approve",
	}), "badge-check")
}

func enableToggle(server api.ToolServer) api.Action {
	args := map[string]string{argServer: server.ID}
	if server.Status == api.ToolServerDisabled {
		return withIcon(api.Run(refEnable, "Enable", args), "power")
	}
	return withIcon(api.Run(refDisable, "Disable", args), "power-off")
}

// credentialActions offer, for each credential reference, the masked prompt and, when a value is stored for an earlier
// plan, to lend it to the current one.
func credentialActions(server api.ToolServer) []api.Action {
	var actions []api.Action
	for _, slot := range server.Credentials {
		actions = append(actions, api.SetToolServerCredential(setTitle(slot), server.ID, slot.Kind, slot.Name))
		if slot.State == "needs-binding" {
			actions = append(actions, useExistingAction(server.ID, slot))
		}
	}
	return actions
}

func credentialAction(serverID string, slot api.ToolServerSlot) api.Action {
	if slot.State == "needs-binding" {
		return useExistingAction(serverID, slot)
	}
	return api.SetToolServerCredential(setTitle(slot), serverID, slot.Kind, slot.Name)
}

func setTitle(slot api.ToolServerSlot) string {
	if slot.Kind == api.ToolServerCredentialEnv {
		return "Bind " + slot.Name
	}
	return "Set Credential " + slot.Name
}

func useExistingAction(serverID string, slot api.ToolServerSlot) api.Action {
	args := map[string]string{argServer: serverID, argKind: slot.Kind, argName: slot.Name}
	return withIcon(api.Run(refUseExisting, "Use Existing "+referenceText(slot.Kind, slot.Name), args), "link")
}

func removeAction(server api.ToolServer) api.Action {
	action := api.Run(refRemove, "Remove", map[string]string{argServer: server.ID})
	return api.Destructive(api.WithConfirmation(action, api.Confirmation{
		Title: "Remove " + server.ID + "?", Message: "Its entry, stored credentials and grants are deleted.",
		ConfirmLabel: "Remove", Destructive: true,
	}))
}

// setupActions add a server: from a typed command line or URL, from pasted JSON, or from another app's list.
func setupActions(sources []api.ToolServerImportSource) []api.Action {
	actions := []api.Action{
		previewPrompt("Add MCP Server", "Command or URL", "npx -y @modelcontextprotocol/server-memory@2025.1.1", api.ToolServerSourceTyped, "plus"),
		previewPrompt("Paste Config", "mcpServers JSON", `{"mcpServers": {}}`, api.ToolServerSourcePasted, "clipboard-paste"),
	}
	for _, source := range sources {
		action := api.Run(refPreview, "Import from "+source.Title, map[string]string{argSource: source.Source})
		action.Subtitle = "Shows what will run before saving"
		actions = append(actions, withIcon(action, "download"))
	}
	return actions
}

// previewPrompt asks for a command line or JSON in the palette composer, then shows the import preview.
func previewPrompt(title, label, placeholder, source, icon string) api.Action {
	action := api.NewInput().Prompt(api.PromptSpec{
		Title: title, SubmitTitle: "Preview",
		Fields: []api.Field{{ID: promptField, Label: label, Type: api.FieldTextarea, Placeholder: placeholder, Required: true}},
		Action: api.Run(refPreview, "Preview", map[string]string{argSource: source}),
	})
	action.Subtitle = "Shows what will run before saving"
	return withIcon(action, icon)
}

const promptField = "text"

func withIcon(action api.Action, icon string) api.Action {
	action.Icon = icon
	return action
}

// dedupeTitles keeps the first action of each title, so the next step is not listed twice.
func dedupeTitles(actions []api.Action) []api.Action {
	seen := map[string]bool{}
	kept := actions[:0]
	for _, action := range actions {
		if !seen[action.Title] {
			seen[action.Title] = true
			kept = append(kept, action)
		}
	}
	return kept
}
