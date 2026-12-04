package tools

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/effects"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

// ToolServerManager is the part of the MCP servers host the chat's management tools use. The AI never writes mcp.json:
// an add or edit is held as an import preview whose Save, the user's Allow, writes and approves exactly the plan the
// question showed; every other change is prepared from host data and made only after the user allows it.
type ToolServerManager interface {
	Overview(ctx context.Context) ([]toolservers.ServerOverview, error)
	PreviewProposal(ctx context.Context, proposal toolservers.ProposedServer, edit bool) (string, toolservers.ImportPreview, error)
	SaveShownImport(ctx context.Context, token, shown string) (toolservers.ImportPreview, error)
	PrepareChange(ctx context.Context, serverID string, kind toolservers.ServerChangeKind) (toolservers.PreparedChange, error)
	ApplyChange(ctx context.Context, change toolservers.PreparedChange) error
}

// errMCPChangeNotTyped refuses a change from a turn the user did not type: background turns never ask.
var errMCPChangeNotTyped = errors.New("MCP server changes need a chat message the user typed: this turn cannot ask the user, " +
	"so nothing was changed. Tell the user to ask for it in the chat, or to use MCP Servers")

// mcpManageTools are the chat's tools that list and change the user's MCP servers.
type mcpManageTools struct {
	host ToolServerManager
}

func (m mcpManageTools) all() []agent.Tool {
	return []agent.Tool{m.list(), m.propose("add_mcp_server", false), m.propose("edit_mcp_server", true), m.change()}
}

func (m mcpManageTools) list() agent.Tool {
	return agent.Tool{
		Name: "list_mcp_servers",
		Description: "List the user's MCP servers: id, status, what each runs or connects to, its tool count and the " +
			"credential slots it needs. Credential values are never shown.",
		Label:  "Listing MCP servers",
		Schema: json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`),
		Run:    m.runList,
	}
}

// proposalSchema is the schema of add_mcp_server and edit_mcp_server: a local program or a remote URL. The host checks
// the id's form and that env and headers hold text, since the schema subset the chat validates has no patterns.
const proposalSchema = `{"type":"object","properties":{` +
	`"id":{"type":"string","minLength":1,"maxLength":24},` +
	`"command":{"type":"string","maxLength":1024},` +
	`"args":{"type":"array","maxItems":64,"items":{"type":"string","maxLength":1024}},` +
	`"cwd":{"type":"string","maxLength":1024},` +
	`"env":{"type":"object"},` +
	`"url":{"type":"string","maxLength":2048},` +
	`"headers":{"type":"object"},` +
	`"timeout":{"type":"number","minimum":1,"maximum":600}},` +
	`"required":["id"],"additionalProperties":false}`

func (m mcpManageTools) propose(name string, edit bool) agent.Tool {
	description := "Propose a new MCP server: a local program (command, args, cwd, env) or a remote server (url, headers). "
	label := "Proposing an MCP server"
	if edit {
		description = "Propose new settings for an existing MCP server, replacing its command, args, cwd and env, or its url and headers. "
		label = "Proposing an MCP server change"
	}
	return agent.Tool{
		Name: name,
		Description: description + "id is 1 to 24 lower-case letters, digits and dashes; env and headers map names to " +
			"text values. The user reviews exactly what will run and saves it, or refuses. Never put a " +
			"credential value in env or headers: write ${secret:<slot>} (or ${env:NAME}) in its place and tell the user to " +
			"set the value in MCP Servers.",
		Label: label, Schema: json.RawMessage(proposalSchema), Confirm: true, DisclosesInPrivateTurn: true,
		Summarize: summarizeMCPServerID,
		Prepare: func(ctx context.Context, args json.RawMessage) (agent.Prepared, error) {
			return m.prepareProposal(ctx, args, edit)
		},
		Run: refuseUnprepared,
	}
}

func (m mcpManageTools) change() agent.Tool {
	return agent.Tool{
		Name:        "change_mcp_server",
		Description: "Enable, disable or remove one of the user's MCP servers, by its id. The user is asked first.",
		Label:       "Changing an MCP server",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","minLength":1,"maxLength":24},"change":{"type":"string","enum":["enable","disable","remove"]}},` +
			`"required":["id","change"],"additionalProperties":false}`),
		Confirm: true, DisclosesInPrivateTurn: true,
		Summarize: summarizeMCPServerID,
		Prepare:   m.prepareChange,
		Run:       refuseUnprepared,
	}
}

type proposalArgs struct {
	ID      string            `json:"id"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Cwd     string            `json:"cwd"`
	Env     map[string]string `json:"env"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Timeout float64           `json:"timeout"`
}

type changeArgs struct {
	ID     string `json:"id"`
	Change string `json:"change"`
}

func summarizeMCPServerID(args json.RawMessage) string {
	var in changeArgs
	_ = json.Unmarshal(args, &in)
	return agent.VisiblePayload(in.ID)
}

// refuseUnprepared is the run of a tool whose every call runs its prepared run; it never runs unprepared.
func refuseUnprepared(context.Context, json.RawMessage) (agent.Result, error) {
	return agent.Result{}, errors.New("this change was not prepared, so nothing was changed")
}

// prepareProposal holds the proposal as a preview before the user is asked: the question shows the host's plan of it,
// and Allow saves exactly that preview by its token.
func (m mcpManageTools) prepareProposal(ctx context.Context, args json.RawMessage, edit bool) (agent.Prepared, error) {
	if !effects.MarkedAsUsers(ctx) {
		return agent.Prepared{}, errMCPChangeNotTyped
	}
	var in proposalArgs
	if err := decodeArgs(args, &in); err != nil {
		return agent.Prepared{}, err
	}
	token, preview, err := m.host.PreviewProposal(ctx, toolservers.ProposedServer{
		ID: in.ID, Command: in.Command, Args: in.Args, Cwd: in.Cwd, Env: in.Env, URL: in.URL, Headers: in.Headers,
		TimeoutSeconds: in.Timeout,
	}, edit)
	if err != nil {
		return agent.Prepared{}, err
	}
	server := preview.Servers[0]
	return agent.Prepared{
		Input:  proposalQuestion(server, edit),
		Target: "mcp-server|" + server.ID + "|" + server.Plan.Fingerprint(),
		Run:    m.saveProposal(token, preview.Fingerprint()),
	}, nil
}

// saveProposal is the user's Save of the held preview, refused unless it is still the preview the question showed.
func (m mcpManageTools) saveProposal(token, shown string) agent.RunFunc {
	return func(ctx context.Context, _ json.RawMessage) (agent.Result, error) {
		if !effects.MarkedAsUsers(ctx) {
			return agent.Result{}, errMCPChangeNotTyped
		}
		preview, err := m.host.SaveShownImport(ctx, token, shown)
		if err != nil {
			return agent.Result{Text: "Nothing was saved: " + err.Error(), Outcome: "Not saved", Failed: true}, nil
		}
		return savedProposalResult(ctx, m.host, preview.Servers[0]), nil
	}
}

func (m mcpManageTools) prepareChange(ctx context.Context, args json.RawMessage) (agent.Prepared, error) {
	if !effects.MarkedAsUsers(ctx) {
		return agent.Prepared{}, errMCPChangeNotTyped
	}
	var in changeArgs
	if err := decodeArgs(args, &in); err != nil {
		return agent.Prepared{}, err
	}
	change, err := m.host.PrepareChange(ctx, in.ID, toolservers.ServerChangeKind(in.Change))
	if err != nil {
		return agent.Prepared{}, err
	}
	return agent.Prepared{
		Input:  changeQuestion(change),
		Target: "mcp-server|" + change.ServerID + "|" + string(change.Kind) + "|" + change.Token,
		Run:    m.applyChange(change),
	}, nil
}

func (m mcpManageTools) applyChange(change toolservers.PreparedChange) agent.RunFunc {
	return func(ctx context.Context, _ json.RawMessage) (agent.Result, error) {
		if !effects.MarkedAsUsers(ctx) {
			return agent.Result{}, errMCPChangeNotTyped
		}
		if err := m.host.ApplyChange(ctx, change); err != nil {
			return agent.Result{Text: "Nothing was changed: " + err.Error(), Outcome: "Not changed", Failed: true}, nil
		}
		outcome := changeOutcomes[change.Kind]
		return agent.Result{Text: outcome + ": the MCP server " + change.ServerID + ".", Outcome: outcome}, nil
	}
}

var changeOutcomes = map[toolservers.ServerChangeKind]string{
	toolservers.ChangeEnable: "Enabled", toolservers.ChangeDisable: "Disabled", toolservers.ChangeRemove: "Removed",
}

// runList answers with the host's sanitized list, wrapped as untrusted and marked private, as PR 3 treats what the
// servers say: ids, commands and URLs come from mcp.json, which code other than the user's can write.
func (m mcpManageTools) runList(ctx context.Context, _ json.RawMessage) (agent.Result, error) {
	servers, err := m.host.Overview(ctx)
	if err != nil {
		return agent.Result{}, err
	}
	return agent.Result{
		Text: agent.UntrustedContent(mcpServerListHeading, serverListText(servers)), Outcome: countServers(len(servers)),
		Private: true,
	}, nil
}
