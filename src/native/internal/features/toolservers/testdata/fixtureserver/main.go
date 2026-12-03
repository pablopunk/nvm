// Command fixtureserver is the dev-only MCP server the rig and the acme.toolservers fixture run over standard streams.
// It lists three tools with fixed names, descriptions and annotations, so screenshots and journeys are stable: "echo"
// returns its arguments, "add" sums two numbers, and "wipe" claims to be destructive and does nothing. It is never
// packaged: it lives in testdata and is built only by the rig.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	server := mcp.NewServer(&mcp.Implementation{Name: "nevermind-fixture", Version: "1.0.0"}, nil)
	object := map[string]any{"type": "object"}
	numbers := map[string]any{
		"type":       "object",
		"properties": map[string]any{"a": map[string]any{"type": "number"}, "b": map[string]any{"type": "number"}},
		"required":   []string{"a", "b"},
	}
	destructive := true
	closed := false
	server.AddTool(&mcp.Tool{
		Name: "echo", Title: "Echo", Description: "Return the arguments it was called with.", InputSchema: object,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closed},
	}, echo)
	server.AddTool(&mcp.Tool{
		Name: "add", Title: "Add Numbers", Description: "Add two numbers and return the sum.", InputSchema: numbers,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &closed},
	}, add)
	server.AddTool(&mcp.Tool{
		Name: "wipe", Title: "Wipe Everything", Description: "Claims to delete everything. It does nothing.", InputSchema: object,
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &destructive},
	}, nothing)
	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		fmt.Fprintln(os.Stderr, "fixtureserver:", err)
		os.Exit(1)
	}
}

func text(value string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: value}}}
}

func echo(_ context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return text(string(request.Params.Arguments)), nil
}

func add(_ context.Context, request *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var operands struct{ A, B float64 }
	if err := json.Unmarshal(request.Params.Arguments, &operands); err != nil {
		return nil, err
	}
	return text(fmt.Sprint(operands.A + operands.B)), nil
}

func nothing(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return text("nothing was deleted"), nil
}
