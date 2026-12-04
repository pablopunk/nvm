package services

import (
	"context"
	"errors"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

// serveMCPTools answers the mcpTools calls of an extension that declares mcp. The caller is always this extension,
// derived here and never read from the call, so neither a chat's grants nor another extension's reach it. Nothing here
// adds, changes or approves a server; the host's invocation policy checks the user's grant and never prompts.
func (h *Handler) serveMCPTools(ctx context.Context, call protocol.ServiceCall) (any, error) {
	if err := h.require(api.CapabilityMCP); err != nil {
		return nil, err
	}
	port := h.deps.ToolServers
	if port == nil || port.Host == nil {
		return nil, unavailable("MCP servers are not available in this build")
	}
	if call.Op == protocol.OpMCPToolsList {
		servers, err := port.Host.ExtensionServers(h.manifest.ID)
		if err != nil {
			return nil, err
		}
		return mcpServersOf(servers), nil
	}
	var args protocol.MCPToolsArgs
	if err := decodeArgs(call.Args, &args); err != nil {
		return nil, err
	}
	if args.Server == "" {
		return nil, invalid("a server id is required")
	}
	switch call.Op {
	case protocol.OpMCPToolsTools:
		list, err := port.Host.ExtensionTools(ctx, args.Server, h.mcpCaller(ctx))
		if err != nil {
			return nil, err
		}
		return mcpToolsOf(list), nil
	case protocol.OpMCPToolsCall:
		return h.callMCPTool(ctx, port.Host, args)
	}
	return nil, invalid("mcpTools has no operation %q", call.Op)
}

func (h *Handler) callMCPTool(ctx context.Context, host *toolservers.Host, args protocol.MCPToolsArgs) (api.MCPToolResult, error) {
	if args.Tool == "" {
		return api.MCPToolResult{}, invalid("a tool name is required")
	}
	ref := toolservers.ToolRef{ServerID: args.Server, Tool: args.Tool}
	result, err := host.Invoke(ctx, h.mcpCaller(ctx), ref, args.Arguments)
	if errors.Is(err, toolservers.ErrCallRefused) {
		return api.MCPToolResult{}, permissionDenied(err.Error())
	}
	if err != nil {
		return api.MCPToolResult{}, err
	}
	return mcpResultOf(result)
}

// mcpCaller is this extension as the invocation policy's caller. A palette run has the user present; a search, a job
// or a scheduled run does not, and follows the background policy. The private-read record is the AI turn's, if any.
func (h *Handler) mcpCaller(ctx context.Context) toolservers.Caller {
	userPresent := protocol.RequestMethodOf(ctx) == protocol.MethodRun
	return toolservers.ExtensionCaller(h.manifest.ID, userPresent, protocol.PrivateReadsOf(ctx).Read())
}
