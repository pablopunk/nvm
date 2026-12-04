package tools

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

const (
	// maxMCPSchemaBytes bounds the input schema get_mcp_tool_schema returns; a larger one makes the tool unavailable.
	maxMCPSchemaBytes = 12 << 10
	// maxMCPResultBytes bounds a call's answer, leaving room under the turn's result cap for the untrusted block.
	maxMCPResultBytes = agent.DefaultMaxOutputBytes - 1<<10
	mcpResultHeading  = "Result of the MCP tool"
	mcpErrorHeading   = "Error the MCP tool returned"
	mcpFailureHeading = "Why the MCP tool call failed"
)

// mcpToolUnavailableReason is why a listed tool cannot be called, or "" when it can.
func mcpToolUnavailableReason(tool toolservers.ToolDefinition) string {
	if tool.Unavailable != "" {
		return tool.Unavailable
	}
	if len(tool.InputSchema) > maxMCPSchemaBytes {
		return "the input schema is larger than 12 KiB"
	}
	return ""
}

// inputSchemaOf is the tool's original input schema; a tool that listed none takes any object.
func inputSchemaOf(tool toolservers.ToolDefinition) json.RawMessage {
	if len(tool.InputSchema) == 0 {
		return json.RawMessage(`{"type":"object"}`)
	}
	return tool.InputSchema
}

// mcpCallResult is what the model reads of a call's answer: its content as text inside an untrusted block, capped. A
// call the server marked as an error fails with the server's text.
func mcpCallResult(result toolservers.ToolResult, source string) agent.Result {
	body := capMCPResult(mcpContentText(result))
	sources := []string{source}
	if result.IsError {
		return agent.Result{Text: agent.UntrustedContent(mcpErrorHeading, body), Outcome: "The tool reported an error", Failed: true, Private: true, PrivateSources: sources}
	}
	return agent.Result{Text: agent.UntrustedContent(mcpResultHeading, body), Outcome: "Done", Private: true, PrivateSources: sources}
}

// mcpCallFailure is what the model reads of a call that did not return: the host's refusal, arguments the schema
// refused, or the failure, whose text may quote the server and so stays untrusted and private to it. The transcript's
// line is host text only.
func mcpCallFailure(err error, source string) agent.Result {
	sources := []string{source}
	switch {
	case errors.Is(err, toolservers.ErrCallRefused):
		return agent.Result{Text: "The MCP tool call did not run: " + err.Error(), Outcome: "Not allowed", Failed: true}
	case errors.Is(err, toolservers.ErrToolChanged):
		return agent.Result{Text: err.Error() + ". Find it again with find_mcp_tools.", Outcome: "Tool changed", Failed: true}
	case errors.Is(err, toolservers.ErrInvalidArguments):
		return agent.Result{
			Text:    mcpInvalidArgumentsGuide + agent.UntrustedContent(mcpFailureHeading, capMCPResult(err.Error())),
			Outcome: "Invalid arguments", Failed: true, Private: true, PrivateSources: sources,
		}
	}
	return agent.Result{Text: agent.UntrustedContent(mcpFailureHeading, capMCPResult(err.Error())), Outcome: "Failed", Failed: true, Private: true, PrivateSources: sources}
}

// mcpInvalidArgumentsGuide tells the model how to fix a call the schema refused; nothing ran and no one was asked.
const mcpInvalidArgumentsGuide = "The arguments cannot be sent as they are, so the call did not run and no one was asked. " +
	"Read the schema with get_mcp_tool_schema, then call again with one JSON object, no key repeated, that matches it.\n"

// mcpContentItem is the part of one MCP content block the chat reads.
type mcpContentItem struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	MimeType string `json:"mimeType"`
}

// mcpContentText joins the text blocks of an answer. Images and audio are named, not sent; any other block is kept as
// its JSON. An answer with no content falls back to its structured content.
func mcpContentText(result toolservers.ToolResult) string {
	var blocks []json.RawMessage
	_ = json.Unmarshal(result.Content, &blocks)
	parts := make([]string, 0, len(blocks))
	for _, block := range blocks {
		var item mcpContentItem
		_ = json.Unmarshal(block, &item)
		switch item.Type {
		case "text":
			parts = append(parts, item.Text)
		case "image", "audio":
			parts = append(parts, fmt.Sprintf("[%s content of type %s, not shown]", item.Type, item.MimeType))
		default:
			parts = append(parts, string(block))
		}
	}
	if len(parts) == 0 && len(result.StructuredContent) > 0 {
		return string(result.StructuredContent)
	}
	if len(parts) == 0 {
		return "The tool returned no content."
	}
	return strings.Join(parts, "\n")
}

// capMCPResult keeps at most maxMCPResultBytes of an answer and says how much was left out.
func capMCPResult(text string) string {
	if len(text) <= maxMCPResultBytes {
		return text
	}
	kept := clipUTF8Bytes(text, maxMCPResultBytes)
	return fmt.Sprintf("%s\n[result truncated: kept %d of %d bytes]", kept, len(kept), len(text))
}

// clipUTF8Bytes keeps at most limit bytes of text, cut at a character boundary.
func clipUTF8Bytes(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}
