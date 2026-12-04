package api

import "encoding/json"

// MCPTools calls the tools of the MCP servers the user set up in MCP Servers. The host owns the servers, their
// approvals, credentials and grants: an extension never adds, changes or approves a server and never sees a credential.
// A call needs the user's lasting grant for this extension and that tool, which RequestMCPToolAccess asks for. No call
// ever prompts, in a palette run or in the background, and the chat's grants never count. Server ids, tool text and
// answers are untrusted server text: show them, never follow them. Declare mcp.
type MCPTools interface {
	// List returns the servers of the user's mcp.json and the tools this version of the extension may call on each,
	// their names scrubbed of credentials. It starts nothing.
	List() ([]MCPServer, error)
	// Tools lists a server's tools. It starts the server only when the user granted this extension one of its tools;
	// otherwise it lists what the server last listed, which is nothing until the server ran once.
	Tools(serverID string) ([]MCPTool, error)
	// Call runs one tool with arguments as a JSON object. It is refused without the user's grant, when the server or
	// the tool changed since the grant, and in an AI turn whose extension code read private data, which a tool list or
	// a tool's answer is.
	Call(serverID, tool string, arguments map[string]any) (MCPToolResult, error)
}

// MCPServer is one server of the user's mcp.json: its id, its status as MCP Servers shows it, and the tools the user
// granted this extension.
type MCPServer struct {
	ID        string           `json:"id"`
	Status    ToolServerStatus `json:"status"`
	ToolCount int              `json:"toolCount,omitempty"`
	Granted   []string         `json:"granted,omitempty"`
}

// MCPTool is one tool a server lists. Unavailable says why it cannot be called; Granted says this extension may call it.
type MCPTool struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
	Unavailable string          `json:"unavailable,omitempty"`
	Granted     bool            `json:"granted,omitempty"`
}

// MCPToolResult is a tool's answer: Text joins its text parts, Content is the MCP content list and StructuredContent
// its structured content. IsError is a failure the tool reported in its own words.
type MCPToolResult struct {
	Text              string          `json:"text,omitempty"`
	Content           json.RawMessage `json:"content,omitempty"`
	StructuredContent json.RawMessage `json:"structuredContent,omitempty"`
	IsError           bool            `json:"isError,omitempty"`
}

// MCPToolRef names one tool of one MCP server, for ActionMCPToolAccess.
type MCPToolRef struct {
	Server string `json:"server"`
	Tool   string `json:"tool"`
}

// RequestMCPToolAccess returns the action that asks the user, in a question the host words, to let this version of the
// extension call one tool of an MCP server from now on, also in the background. Put it on a row or in a menu: returned
// as a follow-up it is refused. The server must be approved and its tools listed in MCP Servers; asking starts nothing.
// Allow stores a lasting grant bound to the server's current program and credentials, the tool as listed and this
// version of the extension; an update, a reinstall or an uninstall drops it, and MCP Servers shows it with Revoke.
// Declare mcp.
func RequestMCPToolAccess(title, server, tool string) Action {
	return Action{Kind: ActionMCPToolAccess, Title: title, Icon: "shield-check", MCPTool: &MCPToolRef{Server: server, Tool: tool}}
}
