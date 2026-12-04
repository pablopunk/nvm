package services

import (
	"context"
	"encoding/json"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

// The payloads of this file cross into the extension child: ids, names, statuses and the launch plan's non-secret
// parts. Credential values, header values and secret env values never appear in them.

func listToolServers(ctx context.Context, host *toolservers.Host) ([]api.ToolServer, error) {
	overviews, err := host.Overview(ctx)
	if err != nil {
		return nil, err
	}
	return toolServersOf(overviews), nil
}

func cachedToolServers(host *toolservers.Host) ([]api.ToolServer, error) {
	overviews, err := host.CachedOverview()
	if err != nil {
		return nil, err
	}
	return toolServersOf(overviews), nil
}

func toolServersOf(overviews []toolservers.ServerOverview) []api.ToolServer {
	servers := make([]api.ToolServer, 0, len(overviews))
	for _, overview := range overviews {
		servers = append(servers, toolServerOf(overview))
	}
	return servers
}

func toolServerOf(overview toolservers.ServerOverview) api.ToolServer {
	server := api.ToolServer{
		ID: overview.ID, Transport: string(overview.Transport), Summary: overview.Summary,
		Status: api.ToolServerStatus(overview.Status), Reason: overview.Reason, ToolsKnown: overview.ToolsKnown,
		ToolCount: overview.ToolCount, StandingGrant: overview.StandingGrant, SignIn: string(overview.SignIn),
		NeedsClientID: overview.NeedsClientID, StoredSignIn: overview.StoredSignIn,
	}
	if overview.Plan != nil {
		server.Program, server.Args = planProgram(*overview.Plan)
		server.Plan = overview.Token
	}
	for _, slot := range overview.Slots {
		server.Credentials = append(server.Credentials, api.ToolServerSlot{
			Kind: string(slot.Reference.Kind), Name: slot.Reference.Name, Sink: sinkLabel(slot.Sink), State: slot.State,
		})
	}
	return server
}

// planProgram is what a plan runs: the resolved executable and its arguments with credential-looking values masked, or
// the full endpoint.
func planProgram(plan toolservers.LaunchPlan) (string, []string) {
	if plan.Target != nil {
		return plan.Target.URL, nil
	}
	if plan.Program != nil {
		return plan.Program.Path, toolservers.MaskedArgs(plan.Args)
	}
	return "", toolservers.MaskedArgs(plan.Args)
}

func sinkLabel(sink toolservers.Sink) string {
	if sink.Kind == toolservers.SinkHeader {
		return "header " + sink.Name
	}
	return "env " + sink.Name
}

func serverTools(ctx context.Context, host *toolservers.Host, serverID string) ([]api.ToolServerTool, error) {
	listed, err := host.ListTools(ctx, serverID)
	if err != nil {
		return nil, err
	}
	granted := map[string]int{}
	for _, grant := range host.Grants(serverID) {
		granted[grant.Tool]++
	}
	tools := make([]api.ToolServerTool, 0, len(listed))
	for _, tool := range listed {
		tools = append(tools, api.ToolServerTool{
			Name: tool.Name, Title: tool.Title, Description: tool.Description, Annotations: annotationWords(tool.Annotations),
			Unavailable: tool.Unavailable, Grants: granted[tool.Name],
		})
	}
	return tools, nil
}

// toolHints are the MCP tool annotations the list shows as plain words. They are the server's claims, never a grant.
var toolHints = []struct{ key, word string }{
	{"readOnlyHint", "Read only"}, {"destructiveHint", "Destructive"}, {"idempotentHint", "Idempotent"},
	{"openWorldHint", "Open world"},
}

func annotationWords(raw json.RawMessage) []string {
	var hints map[string]any
	if len(raw) == 0 || json.Unmarshal(raw, &hints) != nil {
		return nil
	}
	var words []string
	for _, hint := range toolHints {
		if on, _ := hints[hint.key].(bool); on {
			words = append(words, hint.word)
		}
	}
	return words
}

func grantOf(grant toolservers.Grant) api.ToolServerGrant {
	return api.ToolServerGrant{
		Tool: grant.Tool, CallerKind: string(grant.CallerKind), CallerID: grant.CallerID, ChatID: grant.ChatID,
		Scope: string(grant.Scope),
	}
}

func grantsOf(grants []toolservers.Grant) []api.ToolServerGrant {
	converted := make([]api.ToolServerGrant, 0, len(grants))
	for _, grant := range grants {
		converted = append(converted, grantOf(grant))
	}
	return converted
}

func importPreviewOf(token string, preview toolservers.ImportPreview) api.ToolServerImportPreview {
	converted := api.ToolServerImportPreview{Token: token}
	for _, server := range preview.Servers {
		entry := api.ToolServerImportEntry{
			ID: server.ID, SourceKey: server.SourceKey, PlanError: server.PlanError, ProposedGrants: server.ProposedGrants,
		}
		if server.Plan != nil {
			entry.Program, entry.Args = planProgram(*server.Plan)
			entry.StandingGrant = server.Plan.StandingGrant
		}
		for _, reference := range server.NeedsValues {
			entry.NeedsValues = append(entry.NeedsValues, reference.String())
		}
		for _, moved := range server.MovedSecrets {
			entry.MovedSecrets = append(entry.MovedSecrets, sinkLabel(moved.Sink))
		}
		converted.Servers = append(converted.Servers, entry)
	}
	return converted
}
