package protocol

import "encoding/json"

// ServiceMCPTools calls the MCP tools the user granted an extension. It needs the mcp capability.
const ServiceMCPTools = "mcpTools"

// Operations of the mcpTools service. None adds, changes or approves a server, and none carries a credential.
const (
	OpMCPToolsList  = "list"
	OpMCPToolsTools = "tools"
	OpMCPToolsCall  = "call"
)

// MCPToolsArgs names a server for tools, and a server, a tool and its arguments (one JSON object) for call. The caller
// is the extension whose child sent the call; no argument names it.
type MCPToolsArgs struct {
	Server    string          `json:"server"`
	Tool      string          `json:"tool,omitempty"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}
