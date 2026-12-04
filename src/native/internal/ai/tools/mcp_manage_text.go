package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

// The words of the management tools. Every line is host data: what the host computed from mcp.json and the plan,
// never a server's own text. Values the model proposed are written with every hidden character shown.

const (
	maxListedMCPServers = 50
	standingGrantNote   = "Unpinned package: it runs whatever version the registry serves later."
	credentialHowTo     = "Tell the user to open MCP Servers and press Enter on “%s”: Nevermind asks for each value in " +
		"a masked prompt. Never ask the user to type a credential in the chat."
)

// statusWords are the server states as the user reads them in MCP Servers.
var statusWords = map[toolservers.Status]string{
	toolservers.StatusReady: "Ready", toolservers.StatusStarting: "Starting", toolservers.StatusIdle: "Idle",
	toolservers.StatusFailed: "Failed", toolservers.StatusNeedsCredential: "Needs credential",
	toolservers.StatusNeedsBinding: "Needs binding", toolservers.StatusNeedsApproval: "Needs approval",
	toolservers.StatusChanged: "Changed since approval", toolservers.StatusDisabled: "Disabled",
	toolservers.StatusUnavailable: "Unavailable", toolservers.StatusChecking: "Checking",
	toolservers.StatusNeedsSignIn: "Needs sign-in", toolservers.StatusSigningIn: "Signing in",
}

// signInHowTo is what the model tells the user about a server that needs a sign-in. Only the user starts one.
const signInHowTo = "Tell the user to open MCP Servers and press Enter on “%s” to sign in in their browser. " +
	"You cannot sign in for them, and never ask for a password or token in the chat."

// proposalQuestion is the preview the user saves with Allow: the server and exactly what its plan runs or reaches.
func proposalQuestion(server toolservers.ImportedServer, edit bool) string {
	verb := "Add"
	if edit {
		verb = "Change"
	}
	lines := append([]string{verb + " the MCP server " + server.ID}, planLines(*server.Plan, withValues)...)
	for _, reference := range server.NeedsValues {
		lines = append(lines, "Needs a value the user sets in MCP Servers: "+quotedText(reference.String()))
	}
	return strings.Join(lines, "\n")
}

// changeQuestion names the change and what the server runs or reaches.
func changeQuestion(change toolservers.PreparedChange) string {
	verbs := map[toolservers.ServerChangeKind]string{
		toolservers.ChangeEnable: "Enable", toolservers.ChangeDisable: "Disable",
		toolservers.ChangeRemove: "Remove, with its stored credentials and grants,",
	}
	first := verbs[change.Kind] + " the MCP server " + change.ServerID
	if change.Plan == nil {
		return first + "\nConfigured as " + quotedText(change.Summary)
	}
	return strings.Join(append([]string{first}, planLines(*change.Plan, withoutValues)...), "\n")
}

// savedProposalResult tells the model what the save did, from the host's list after it: the status, and the
// credentials the user still has to set.
func savedProposalResult(ctx context.Context, host ToolServerManager, saved toolservers.ImportedServer) agent.Result {
	text := "Saved the MCP server " + saved.ID + "."
	servers, err := host.Overview(ctx)
	if err != nil {
		return agent.Result{Text: text, Outcome: "Saved"}
	}
	for _, server := range servers {
		if server.ID != saved.ID {
			continue
		}
		text += " Status: " + statusWords[server.Status] + "."
		if missing := missingCredentials(server); len(missing) > 0 {
			text += " It needs " + strings.Join(missing, ", ") + ". " + fmt.Sprintf(credentialHowTo, server.ID)
		}
		if server.Status == toolservers.StatusNeedsSignIn {
			text += " " + fmt.Sprintf(signInHowTo, server.ID)
		}
		if server.Status == toolservers.StatusNeedsApproval || server.Status == toolservers.StatusChanged {
			text += " It changed after the user was asked, so it was saved but not approved: the user approves it in MCP Servers."
		}
	}
	return agent.Result{Text: text, Outcome: "Saved"}
}

// missingCredentials names each reference with no value or binding the server can use, and where it goes.
func missingCredentials(server toolservers.ServerOverview) []string {
	var missing []string
	for _, slot := range server.Slots {
		if slot.State != toolservers.SlotSet {
			missing = append(missing, slot.Reference.String()+" ("+string(slot.Sink.Kind)+" "+quotedText(slot.Sink.Name)+")")
		}
	}
	return missing
}

// mcpServerListHeading opens the list's untrusted block: ids, commands and URLs come from mcp.json, which anything
// that writes the user's files can fill.
const mcpServerListHeading = "The user's MCP servers"

// serverListText is one line per server: id, status, what it runs or reaches (arguments masked, URLs without their
// query), tools and missing credentials, never an env or header value. The failure text of a server is its own output
// and is left out.
func serverListText(servers []toolservers.ServerOverview) string {
	if len(servers) == 0 {
		return "The user has no MCP servers."
	}
	lines := make([]string, 0, len(servers)+1)
	for i, server := range servers {
		if i == maxListedMCPServers {
			lines = append(lines, fmt.Sprintf("…and %d more.", len(servers)-i))
			break
		}
		lines = append(lines, serverLine(server))
	}
	return strings.Join(lines, "\n")
}

func serverLine(server toolservers.ServerOverview) string {
	parts := []string{quotedText(server.ID), statusWords[server.Status]}
	if lines := planOf(server); len(lines) > 0 {
		parts = append(parts, lines[0])
	} else {
		parts = append(parts, "configured as "+summaryText(server))
	}
	if server.ToolsKnown {
		parts = append(parts, fmt.Sprintf("%d %s", server.ToolCount, plural(server.ToolCount, "tool", "tools")))
	}
	if missing := missingCredentials(server); len(missing) > 0 {
		parts = append(parts, "needs "+strings.Join(missing, ", "))
	}
	if server.Status == toolservers.StatusNeedsSignIn {
		parts = append(parts, "the user signs in from MCP Servers; you cannot start it")
	}
	return strings.Join(parts, " — ")
}

func planOf(server toolservers.ServerOverview) []string {
	if server.Plan == nil {
		return nil
	}
	return planLines(*server.Plan, withoutValues)
}

// summaryText is a server's configured executable, its arguments' masking applied, or its host, which the host
// already reduced to a placeholder when the URL cannot be parsed.
func summaryText(server toolservers.ServerOverview) string {
	if server.Transport == toolservers.TransportHTTP {
		return quotedText(server.Summary)
	}
	return quotedText(toolservers.MaskedArgs([]string{server.Summary})[0])
}

func countServers(n int) string {
	return fmt.Sprintf("%d MCP %s", n, plural(n, "server", "servers"))
}
