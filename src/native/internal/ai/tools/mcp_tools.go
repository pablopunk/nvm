package tools

import (
	"context"
	"encoding/json"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/effects"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

// ToolServerHost is the part of the MCP servers host the chat's MCP tools use: the server list, each server's tools
// for the turn catalog, and Invoke, the one way to call a tool. It never starts a server that is not approved, enabled
// and bound, and it scrubs what it returns of the credentials it lends.
type ToolServerHost interface {
	Overview(ctx context.Context) ([]toolservers.ServerOverview, error)
	CatalogTools(ctx context.Context, serverID string) (toolservers.Catalog, error)
	Invoke(ctx context.Context, caller toolservers.Caller, ref toolservers.ToolRef, arguments json.RawMessage) (toolservers.ToolResult, error)
}

// mcpTools are the three fixed chat tools over the user's MCP servers. Their names and schemas never change; the
// servers' tools are reached through a per-turn catalog of ids. Every reply that holds server text is untrusted and
// private data of the servers it came from (agent.Result.PrivateSources): it reaches the model in this turn only, and
// it makes a later call to any other server a one-shot disclosure question. A server's own text is no secret to it.
type mcpTools struct {
	host  ToolServerHost
	turns *mcpTurnCatalogs
}

func newMCPTools(host ToolServerHost) mcpTools {
	return mcpTools{host: host, turns: newMCPTurnCatalogs()}
}

func (m mcpTools) all() []agent.Tool {
	return []agent.Tool{m.find(), m.schema(), m.call()}
}

func (m mcpTools) find() agent.Tool {
	return agent.Tool{
		Name: "find_mcp_tools",
		Description: "Search the tools of the user's MCP servers by what they do. Returns at most 8 tools, each with an id " +
			"that works in this turn only, and names the servers that cannot be used and why. Pass server to search one server.",
		Label: "Searching MCP tools",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"query":{"type":"string","maxLength":200},"server":{"type":"string","maxLength":64}},` +
			`"required":["query"],"additionalProperties":false}`),
		// Starting a server is bounded per server; the search as a whole waits for each of them.
		Timeout:   -1,
		Summarize: summarizeMCPQuery,
		Run:       m.runFind,
	}
}

func (m mcpTools) schema() agent.Tool {
	return agent.Tool{
		Name:        "get_mcp_tool_schema",
		Description: "Read the JSON Schema of the arguments of one MCP tool, by the id find_mcp_tools gave in this turn.",
		Label:       "Reading an MCP tool's arguments",
		Schema:      json.RawMessage(schemaRequiredString("id", 1, 300)),
		Summarize:   summarizeMCPID,
		Run:         m.runSchema,
	}
}

func (m mcpTools) call() agent.Tool {
	return agent.Tool{
		Name: "call_mcp_tool",
		Description: "Call one MCP tool by the id find_mcp_tools gave in this turn, with arguments that match its schema. " +
			"The user is asked before the call runs.",
		Label: "Calling an MCP tool",
		Schema: json.RawMessage(`{"type":"object","properties":{` +
			`"id":{"type":"string","minLength":1,"maxLength":300},"arguments":{"type":"object"}},` +
			`"required":["id"],"additionalProperties":false}`),
		// The host asks the user inside the call, which must not count, and bounds the call's own active time.
		Timeout:   -1,
		Summarize: summarizeMCPCall,
		Run:       m.runCall,
	}
}

type findMCPArgs struct {
	Query  string `json:"query"`
	Server string `json:"server"`
}

type mcpIDArgs struct {
	ID string `json:"id"`
}

type callMCPArgs struct {
	ID        string          `json:"id"`
	Arguments json.RawMessage `json:"arguments"`
}

func summarizeMCPQuery(args json.RawMessage) string {
	var in findMCPArgs
	_ = json.Unmarshal(args, &in)
	return agent.VisiblePayload(in.Query)
}

func summarizeMCPID(args json.RawMessage) string {
	var in mcpIDArgs
	_ = json.Unmarshal(args, &in)
	return agent.VisiblePayload(in.ID)
}

// summarizeMCPCall is the whole payload the call sends, as the user approves it: the id and the canonical arguments.
func summarizeMCPCall(args json.RawMessage) string {
	var in callMCPArgs
	_ = json.Unmarshal(args, &in)
	if len(in.Arguments) == 0 {
		return agent.VisiblePayload(in.ID)
	}
	return agent.VisiblePayload(in.ID + " " + agent.CanonicalArguments(in.Arguments))
}

func (m mcpTools) runSchema(ctx context.Context, args json.RawMessage) (agent.Result, error) {
	var in mcpIDArgs
	if err := decodeArgs(args, &in); err != nil {
		return agent.Result{}, err
	}
	catalog, err := m.turns.of(ctx)
	if err != nil {
		return agent.Result{}, err
	}
	tool, err := catalog.lookup(in.ID)
	if err != nil {
		return agent.Result{Text: err.Error(), Outcome: "Unknown id", Failed: true}, nil
	}
	if reason := mcpToolUnavailableReason(tool.definition); reason != "" {
		return agent.Result{Text: "This tool cannot be used: " + reason, Outcome: "Unavailable", Failed: true}, nil
	}
	return agent.Result{
		Text: agent.UntrustedContent(mcpSchemaHeading, string(inputSchemaOf(tool.definition))), Outcome: "Read the arguments",
		Private: true, PrivateSources: []string{tool.source()},
	}, nil
}

func (m mcpTools) runCall(ctx context.Context, args json.RawMessage) (agent.Result, error) {
	var in callMCPArgs
	if err := decodeArgs(args, &in); err != nil {
		return agent.Result{}, err
	}
	catalog, err := m.turns.of(ctx)
	if err != nil {
		return agent.Result{}, err
	}
	if err := catalog.admitDispatch(); err != nil {
		return agent.Result{Text: err.Error(), Outcome: "Too many MCP calls", Failed: true}, nil
	}
	tool, err := catalog.lookup(in.ID)
	if err != nil {
		return agent.Result{Text: err.Error(), Outcome: "Unknown id", Failed: true}, nil
	}
	arguments := in.Arguments
	if len(arguments) == 0 {
		arguments = json.RawMessage(`{}`)
	}
	result, err := m.host.Invoke(ctx, chatCaller(ctx, tool), toolRefOf(tool), arguments)
	if ctx.Err() != nil {
		return agent.Result{}, ctx.Err()
	}
	if err != nil {
		return mcpCallFailure(err, tool.source()), nil
	}
	return mcpCallResult(result, tool.source()), nil
}

// chatCaller is the host-derived caller of a chat's MCP call to tool, from the trusted entry point that started the
// turn: a turn the user typed is an interactive chat whose user is present; any other turn (an extension's prompt, a
// regenerate, a retry) is a background run of that chat, which never prompts and needs a background grant. The call
// is private when the turn read private data from anything but the tool's own source. The model never names it.
func chatCaller(ctx context.Context, tool mcpCatalogTool) toolservers.Caller {
	chatID := agent.ConversationFrom(ctx)
	private := !agent.PrivateDataFrom(ctx).ReadOnlyFrom(tool.source())
	if !effects.MarkedAsUsers(ctx) {
		return toolservers.Caller{Kind: toolservers.CallerBackground, ID: backgroundChatCallerID(chatID), ChatID: chatID, PrivateData: private}
	}
	return toolservers.Caller{Kind: toolservers.CallerChat, ChatID: chatID, UserPresent: true, PrivateData: private}
}

// backgroundChatCallerID names a chat's background turns as a caller of the background policy.
func backgroundChatCallerID(chatID string) string {
	return "chat:" + chatID
}

// toolRefOf names the identity the turn found the tool under, so the host refuses a call when the server's launch,
// its credentials or the tool's definition changed since.
func toolRefOf(tool mcpCatalogTool) toolservers.ToolRef {
	return toolservers.ToolRef{
		ServerID: tool.serverID, Tool: tool.definition.Name, Fingerprint: tool.definition.SourceFingerprint,
		LaunchFingerprint: tool.launch, BindingsFingerprint: tool.bindings,
	}
}
