package services

import (
	"context"
	"errors"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

// MCP call budgets: attempts per extension request, refused ones included, and per extension per minute.
const (
	mcpCallsPerRun    = 20
	mcpCallsPerMinute = 60
)

// NewForInstallation returns the services of one installed version of an extension, named by the revision of its
// files. MCP grants bind it, so another version of the extension never uses them.
func NewForInstallation(deps Deps, manifest api.Manifest, revision string) *Handler {
	h := New(deps, manifest)
	h.installation = revision
	return h
}

// serveMCPTools answers the mcpTools calls of an extension that declares mcp. The caller is always this installation
// of the extension, derived here and never read from the call, so neither a chat's grants nor another extension's
// reach it. Nothing here adds, changes or approves a server; the host's invocation policy checks the user's grant and
// never prompts.
func (h *Handler) serveMCPTools(ctx context.Context, call protocol.ServiceCall) (any, error) {
	if err := h.require(api.CapabilityMCP); err != nil {
		return nil, err
	}
	port := h.deps.ToolServers
	if port == nil || port.Host == nil {
		return nil, unavailable("MCP servers are not available in this build")
	}
	if call.Op == protocol.OpMCPToolsList {
		servers, err := port.Host.ExtensionServers(ctx, h.mcpCaller(ctx))
		if err != nil {
			return nil, err
		}
		return boundedReply(mcpServersOf(servers))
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
		return boundedReply(mcpToolsOf(list))
	case protocol.OpMCPToolsCall:
		return h.callMCPTool(ctx, port.Host, args)
	}
	return nil, invalid("mcpTools has no operation %q", call.Op)
}

func (h *Handler) callMCPTool(ctx context.Context, host *toolservers.Host, args protocol.MCPToolsArgs) (any, error) {
	if args.Tool == "" {
		return nil, invalid("a tool name is required")
	}
	if err := h.admitMCPCall(ctx); err != nil {
		return nil, err
	}
	ref := toolservers.ToolRef{ServerID: args.Server, Tool: args.Tool}
	result, err := host.Invoke(ctx, h.mcpCaller(ctx), ref, args.Arguments)
	if errors.Is(err, toolservers.ErrCallRefused) {
		return nil, permissionDenied(err.Error())
	}
	if err != nil {
		return nil, err
	}
	return boundedReply(mcpResultOf(result))
}

// admitMCPCall counts the call against the request's and the extension's budgets before the host sees it.
func (h *Handler) admitMCPCall(ctx context.Context) error {
	if !protocol.TakeRunAttempt(ctx, protocol.ServiceMCPTools, mcpCallsPerRun) {
		return quota(fmt.Errorf("one run may make at most %d MCP tool calls", mcpCallsPerRun))
	}
	if !h.mcpCalls.allow() {
		return quota(fmt.Errorf("MCP tool calls are rate limited to %d per minute; wait a minute and try again", mcpCallsPerMinute))
	}
	return nil
}

// mcpCaller is this installation as the invocation policy's caller. A palette run has the user present; a search, a
// job or a scheduled run does not, and follows the background policy. The private-read record is the AI turn's, if any.
func (h *Handler) mcpCaller(ctx context.Context) toolservers.Caller {
	installation := toolservers.ExtensionInstallation{ID: h.manifest.ID, Revision: h.installation}
	userPresent := protocol.RequestMethodOf(ctx) == protocol.MethodRun
	return toolservers.ExtensionCaller(installation, userPresent, protocol.PrivateReadsOf(ctx).Read())
}
