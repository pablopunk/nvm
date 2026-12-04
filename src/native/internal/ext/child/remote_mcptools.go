package child

import (
	"encoding/json"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// remoteMCPTools calls the MCP tools the user granted this extension. The host checks the grant, starts the server
// and lends its credentials; the child only ever sees ids, tool text and scrubbed answers.
type remoteMCPTools struct {
	link *hostLink
}

func (m remoteMCPTools) List() ([]api.MCPServer, error) {
	var servers []api.MCPServer
	err := m.link.Call(protocol.ServiceMCPTools, protocol.OpMCPToolsList, nil, &servers)
	return servers, err
}

func (m remoteMCPTools) Tools(serverID string) ([]api.MCPTool, error) {
	var tools []api.MCPTool
	err := m.link.Call(protocol.ServiceMCPTools, protocol.OpMCPToolsTools, protocol.MCPToolsArgs{Server: serverID}, &tools)
	return tools, err
}

func (m remoteMCPTools) Call(serverID, tool string, arguments map[string]any) (api.MCPToolResult, error) {
	encoded, err := json.Marshal(argumentsObject(arguments))
	if err != nil {
		return api.MCPToolResult{}, err
	}
	var result api.MCPToolResult
	args := protocol.MCPToolsArgs{Server: serverID, Tool: tool, Arguments: encoded}
	err = m.link.Call(protocol.ServiceMCPTools, protocol.OpMCPToolsCall, args, &result)
	return result, err
}

// argumentsObject sends no arguments as an empty object, the form an MCP tool call takes.
func argumentsObject(arguments map[string]any) map[string]any {
	if arguments == nil {
		return map[string]any{}
	}
	return arguments
}
