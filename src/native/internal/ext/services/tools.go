package services

import (
	"context"
	"encoding/json"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// AIToolHost lists and runs the AI tools enabled extensions declare, for the tools service. A tool of a disabled
// extension is unknown. A refusal, such as an unknown tool or arguments that do not fit its input, wraps
// api.ErrInvalidInput and runs nothing.
type AIToolHost interface {
	List(query string) []api.AIToolRecord
	// Plan finds the tool and checks args against its input from host data alone, without running extension code.
	Plan(extensionID, tool string, args json.RawMessage) (protocol.ToolPlan, error)
	// Call runs the tool. A tool whose class asks every time needs grant, the user's one-shot approval of this exact
	// call; it covers the call alone, never the tool's own service calls.
	Call(ctx context.Context, extensionID, tool string, args json.RawMessage, grant *protocol.EffectGrant) (json.RawMessage, error)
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
	return h.deps.Tools.Call(ctx, args.ExtensionID, args.Tool, plan.Args, grant)
}

// approvedEffect asks the user about a call whose class asks, and for a class that asks every time mints the one-shot
// grant of the exact call the user allowed. A sensitive read is asked about and gets no grant: it changes nothing.
func (h *Handler) approvedEffect(ctx context.Context, plan protocol.ToolPlan) (*protocol.EffectGrant, error) {
	asksEachTime := protocol.AIToolAsksEachTime(plan.Tool.Class)
	if !asksEachTime && plan.Tool.Class != api.AIToolSensitiveRead {
		return nil, nil
	}
	if err := h.confirmDestructive(ctx, plan.Question()); err != nil {
		return nil, err
	}
	if !asksEachTime {
		return nil, nil
	}
	return protocol.MintEffectGrant(plan.EffectBinding()), nil
}
