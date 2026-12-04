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
	actions = append(actions, signInActions(server)...)
	if server.StoredSignIn {
		actions = append(actions, signOutAction(server))
	}
	actions = append(actions,
		withIcon(api.ToolServerConfig("Edit JSON", api.ToolServerConfigEdit, server.ID, nil), "file-json"),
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
				return credentialAction(server, slot), true
			}
		}
	case api.ToolServerNeedsSignIn:
		if server.NeedsClientID {
			return clientIDAction(server), true
		}
		return signInAction(server), true
	}
	return api.Action{}, false
}

// Sign-in states of api.ToolServer.SignIn.
const (
	signInNeeded    = "needs-sign-in"
	signInSigningIn = "signing-in"
	signInSignedIn  = "signed-in"
)

// signInActions are the OAuth actions of a remote server that can sign in: sign in (again) and set the client ID its
// service needs. Sign Out is offered apart, whenever the keychain holds tokens for the id, whatever the row's state.
func signInActions(server api.ToolServer) []api.Action {
	if server.SignIn == "" {
		return nil
	}
	actions := []api.Action{signInAction(server)}
	if server.NeedsClientID {
		actions = append(actions, clientIDAction(server))
	}
	return actions
}

// signInAction is the host's browser sign-in, for the plan the row showed. Only the user choosing it starts one.
func signInAction(server api.ToolServer) api.Action {
	title := "Sign In"
	if server.SignIn == signInSignedIn {
		title = "Sign In Again"
	}
	action := api.SignInToolServer(title, server.ID, server.Plan)
	action.Subtitle = "Opens the sign-in page of " + server.Program + " in your browser"
	return action
}

func clientIDAction(server api.ToolServer) api.Action {
	action := api.SetToolServerClientID("Set OAuth Client ID", server.ID, server.Plan)
	action.Subtitle = "Its sign-in service does not register apps"
	return action
}

// signOutAction asks first: it forgets the tokens and asks the service to revoke them.
func signOutAction(server api.ToolServer) api.Action {
	action := api.Run(refSignOut, "Sign Out", map[string]string{argServer: server.ID})
	return withIcon(api.WithConfirmation(action, api.Confirmation{
		Title: "Sign out of " + server.ID + "?", Message: "Its tokens are deleted and the sign-in service is asked to revoke them.",
		ConfirmLabel: "Sign Out",
	}), "log-out")
}

func needsApproval(server api.ToolServer) bool {
	return server.Status == api.ToolServerNeedsApproval || server.Status == api.ToolServerChanged
}

// approveAction asks with the exact program or endpoint the host computed, then approves it.
func approveAction(server api.ToolServer) api.Action {
	message := "Runs " + destination(server) + "."
	if server.StandingGrant {
		message += " " + standingGrantWarning
	}
	title := "Approve Program"
	if server.Transport == "http" {
		title, message = "Approve Endpoint", "Connects to "+server.Program+"."
	}
	action := api.Run(refApprove, title, map[string]string{argServer: server.ID, argPlan: server.Plan})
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
		actions = append(actions, api.SetToolServerCredential(setTitle(slot), server.ID, server.Plan, slot.Kind, slot.Name))
		if slot.State == "needs-binding" {
			actions = append(actions, useExistingAction(server, slot))
		}
	}
	return actions
}

func credentialAction(server api.ToolServer, slot api.ToolServerSlot) api.Action {
	if slot.State == "needs-binding" {
		return useExistingAction(server, slot)
	}
	return api.SetToolServerCredential(setTitle(slot), server.ID, server.Plan, slot.Kind, slot.Name)
}

func setTitle(slot api.ToolServerSlot) string {
	if slot.Kind == api.ToolServerCredentialEnv {
		return "Bind " + slot.Name
	}
	return "Set Credential " + slot.Name
}

// useExistingAction asks first, naming exactly where the stored value will go.
func useExistingAction(server api.ToolServer, slot api.ToolServerSlot) api.Action {
	args := map[string]string{argServer: server.ID, argPlan: server.Plan, argKind: slot.Kind, argName: slot.Name}
	reference := referenceText(slot.Kind, slot.Name)
	action := api.WithConfirmation(api.Run(refUseExisting, "Use Existing "+reference, args), api.Confirmation{
		Title: "Use the stored " + reference + "?", ConfirmLabel: "Use It",
		Message: "Sends it to " + destination(server) + " as " + slot.Sink + ".",
	})
	return withIcon(action, "link")
}

// destination is where a server's credentials go: the resolved program and its arguments, or the exact endpoint.
func destination(server api.ToolServer) string {
	return strings.TrimSpace(server.Program + " " + strings.Join(server.Args, " "))
}

func removeAction(server api.ToolServer) api.Action {
	action := api.Run(refRemove, "Remove", map[string]string{argServer: server.ID})
	return api.Destructive(api.WithConfirmation(action, api.Confirmation{
		Title: "Remove " + server.ID + "?", Message: "Its entry, stored credentials and grants are deleted.",
		ConfirmLabel: "Remove", Destructive: true,
	}))
}

// setupActions add a server: from a typed command line or URL, from pasted JSON, or from another app's list. Typed
// and pasted config goes to a host-owned editor; the host previews it and shows the preview here by its token.
func setupActions(sources []api.ToolServerImportSource) []api.Action {
	held := &api.ActionRef{ID: refPreviewHeld}
	add := api.ToolServerConfig("Add MCP Server", api.ToolServerConfigAdd, "", held)
	add.Subtitle = "Shows what will run before saving"
	paste := api.ToolServerConfig("Paste Config", api.ToolServerConfigPaste, "", held)
	paste.Subtitle = "Shows what will run before saving"
	actions := []api.Action{withIcon(add, "plus"), withIcon(paste, "clipboard-paste")}
	for _, source := range sources {
		action := api.Run(refPreview, "Import from "+source.Title, map[string]string{argSource: source.Source})
		action.Subtitle = "Shows what will run before saving"
		actions = append(actions, withIcon(action, "download"))
	}
	return actions
}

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
