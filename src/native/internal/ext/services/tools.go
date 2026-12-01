package services

import (
	"context"
	"encoding/json"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// AIToolHost lists, plans and dispatches the AI tools enabled extensions declare, for the tools service and the chat's
// programs. A tool of a disabled extension is unknown. A refusal, such as an unknown tool or arguments that are
// ambiguous or do not fit its input, wraps api.ErrInvalidInput and runs nothing.
type AIToolHost interface {
	List(query string) []api.AIToolRecord
	// Plan finds the tool, normalizes args once and checks them against its input from host data alone, without running
	// extension code.
	Plan(extensionID, tool string, args json.RawMessage) (protocol.ToolPlan, error)
	// Dispatch runs plan, the same plan the user was asked about. A class that asks needs grant, the user's one-shot
	// approval of this plan; it covers the call alone, never the tool's own service calls. The dispatch refuses a plan
	// whose extension was reloaded or whose class changed since.
	Dispatch(ctx context.Context, plan protocol.ToolPlan, grant *protocol.EffectGrant) (protocol.ToolOutcome, error)
}

// serveTools lists the AI tools of enabled extensions with the tools declaration and, from a palette action or a
// conversation program, calls one. A call whose class asks the user waits for the confirmation port, which is the
// chat's gate for a program; the extension cannot answer it.
func (h *Handler) serveTools(ctx context.Context, call protocol.ServiceCall) (any, error) {
	if h.deps.Tools == nil {
		return nil, unavailable("extension AI tools are not available in this build")
	}
	if err := h.require(api.CapabilityTools); err != nil {
		return nil, err
	}
	switch call.Op {
	case protocol.OpList:
		var args protocol.QueryArgs
		if err := decodeArgs(call.Args, &args); err != nil {
			return nil, err
		}
		return h.deps.Tools.List(args.Query), nil
	case protocol.OpCall:
		return h.callTool(ctx, call)
	}
	return nil, invalid("tools has no operation %q", call.Op)
}

func (h *Handler) callTool(ctx context.Context, call protocol.ServiceCall) (json.RawMessage, error) {
	if err := requireRun(protocol.RequestMethodOf(ctx), "calling an extension's AI tool"); err != nil {
		return nil, err
	}
	var args protocol.ToolCallArgs
	if err := decodeArgs(call.Args, &args); err != nil {
		return nil, err
	}
	switch {
	case args.ExtensionID == "" || args.Tool == "":
		return nil, invalid("a tool call needs the extension id and the tool name")
	case args.ExtensionID == h.manifest.ID:
		return nil, invalid("an extension runs its own tools directly, not through the tools service")
	}
	plan, err := h.deps.Tools.Plan(args.ExtensionID, args.Tool, args.Args)
	if err != nil {
		return nil, err
	}
	grant, err := h.approvedEffect(ctx, plan)
	if err != nil {
		return nil, err
	}
	outcome, err := h.deps.Tools.Dispatch(ctx, plan, grant)
	return outcome.Data, err
}

// approvedEffect asks the user about a call whose class asks, the sensitive read included, and mints the one-shot grant
// of the plan the user allowed.
func (h *Handler) approvedEffect(ctx context.Context, plan protocol.ToolPlan) (*protocol.EffectGrant, error) {
	if !protocol.AIToolNeedsGrant(plan.Tool.Class) {
		return nil, nil
	}
	if err := h.confirmDestructive(ctx, plan.Question()); err != nil {
		return nil, err
	}
	return protocol.MintEffectGrant(plan.EffectBinding()), nil
}
