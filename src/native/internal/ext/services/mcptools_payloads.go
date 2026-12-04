package services

import (
	"encoding/json"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

// maxMCPReplyBytes caps the encoded data of one mcpTools reply, so the reply line with its envelope stays under the
// protocol's line bound.
const maxMCPReplyBytes = protocol.MaxLineBytes - 64<<10

// The payloads of this file cross into the extension child: server ids, statuses, tool names and the server's own
// text and answers, which the host scrubbed of every credential it lent. No program, endpoint, credential or grant
// fingerprint appears in them.

func mcpServersOf(servers []toolservers.ExtensionServer) []api.MCPServer {
	converted := make([]api.MCPServer, 0, len(servers))
	for _, server := range servers {
		converted = append(converted, api.MCPServer{
			ID: server.ID, Status: api.ToolServerStatus(server.Status), ToolCount: server.ToolCount, Granted: server.Granted,
		})
	}
	return converted
}

func mcpToolsOf(list toolservers.ExtensionToolList) []api.MCPTool {
	tools := make([]api.MCPTool, 0, len(list.Tools))
	for _, tool := range list.Tools {
		tools = append(tools, api.MCPTool{
			Name: tool.Name, Title: tool.Title, Description: tool.Description, InputSchema: tool.InputSchema,
			Unavailable: tool.Unavailable, Granted: list.Granted[tool.Name],
		})
	}
	return tools
}

func mcpResultOf(result toolservers.ToolResult) api.MCPToolResult {
	return api.MCPToolResult{
		Text: textOfContent(result.Content), Content: result.Content, StructuredContent: result.StructuredContent, IsError: result.IsError,
	}
}

// boundedReply is the reply as it will be encoded, or a normal failure when it would not fit one protocol line, such
// as a tool's very large answer or a catalog of very long schemas.
func boundedReply(reply any) (any, error) {
	encoded, err := json.Marshal(reply)
	if err != nil {
		return nil, err
	}
	if len(encoded) > maxMCPReplyBytes {
		return nil, invalid("the MCP reply is %d bytes, over the %d bytes one reply may carry", len(encoded), maxMCPReplyBytes)
	}
	return json.RawMessage(encoded), nil
}

// textOfContent joins the text parts of an MCP content list, one per line.
func textOfContent(content json.RawMessage) string {
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(content, &parts) != nil {
		return ""
	}
	var texts []string
	for _, part := range parts {
		if part.Type == "text" {
			texts = append(texts, part.Text)
		}
	}
	return strings.Join(texts, "\n")
}
