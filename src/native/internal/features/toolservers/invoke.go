package toolservers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

// Invoke refusals.
var (
	ErrUnknownTool             = errors.New("the server has no such tool")
	ErrToolUnavailable         = errors.New("the tool is unavailable")
	ErrCallRefused             = errors.New("the tool call was refused")
	ErrChangedDuringApproval   = errors.New("the server changed while the question was open")
	errNoAskerForInteractiveUI = errors.New("no one can answer the question")
)

// ToolRef names one tool of one server.
type ToolRef struct {
	ServerID string
	Tool     string
}

// Question is what the host asks the user before a call: host data only, never server text as wording.
type Question struct {
	Caller   Caller
	ServerID string
	Tool     ToolDefinition
	Decision Decision
}

// Answer is the user's reply. Scope is empty for "Allow once" and for a one-shot disclosure approval.
type Answer struct {
	Allowed bool
	Scope   GrantScope
}

// Asker asks the user about one call. The ai adapter implements it; background and extension callers never reach it.
type Asker interface {
	Ask(ctx context.Context, question Question) (Answer, error)
}

// Invoke is the only way to call an MCP tool. It starts the server through Start, applies the invocation policy to
// the host-derived caller, asks when the policy says so, rechecks everything after the question, and dispatches.
func (h *Host) Invoke(ctx context.Context, caller Caller, ref ToolRef, arguments json.RawMessage) (ToolResult, error) {
	started, tool, err := h.startForTool(ctx, ref)
	if err != nil {
		return ToolResult{}, err
	}
	grant := grantContext{serverID: ref.ServerID, tool: tool, launchFingerprint: started.LaunchFingerprint, bindingsFingerprint: started.BindingsFingerprint}
	decision := Decide(caller, hasGrant(h.deps.Ledger, grant, caller))
	switch decision.Outcome {
	case OutcomeRefuse:
		return ToolResult{}, fmt.Errorf("%w: %s", ErrCallRefused, decision.Reason)
	case OutcomeAsk, OutcomeAskDisclosure:
		if started, err = h.askThenRecheck(ctx, caller, started, grant, decision); err != nil {
			return ToolResult{}, err
		}
	}
	return started.generation.call(ctx, ref.Tool, arguments)
}

func (h *Host) startForTool(ctx context.Context, ref ToolRef) (Started, ToolDefinition, error) {
	started, err := h.Start(ctx, ref.ServerID)
	if err != nil {
		return Started{}, ToolDefinition{}, err
	}
	tool, ok := started.Tool(ref.Tool)
	if !ok {
		return Started{}, ToolDefinition{}, fmt.Errorf("%w: %q", ErrUnknownTool, ref.Tool)
	}
	if tool.Unavailable != "" {
		return Started{}, ToolDefinition{}, fmt.Errorf("%w: %s", ErrToolUnavailable, tool.Unavailable)
	}
	return started, tool, nil
}

// askThenRecheck asks the user, stores a grant for a lasting answer, and then starts over: the config, approval,
// bindings and tool definition must be exactly those the question showed.
func (h *Host) askThenRecheck(ctx context.Context, caller Caller, started Started, grant grantContext, decision Decision) (Started, error) {
	if h.deps.Asker == nil {
		return Started{}, fmt.Errorf("%w: %v", ErrCallRefused, errNoAskerForInteractiveUI)
	}
	answer, err := h.deps.Asker.Ask(ctx, Question{Caller: caller, ServerID: grant.serverID, Tool: grant.tool, Decision: decision})
	if err != nil {
		return Started{}, err
	}
	if !answer.Allowed {
		return Started{}, fmt.Errorf("%w: the user declined", ErrCallRefused)
	}
	again, tool, err := h.startForTool(ctx, ToolRef{ServerID: grant.serverID, Tool: grant.tool.Name})
	if err != nil {
		return Started{}, err
	}
	if again.LaunchFingerprint != started.LaunchFingerprint || again.BindingsFingerprint != started.BindingsFingerprint ||
		tool.Fingerprint() != grant.tool.Fingerprint() {
		return Started{}, ErrChangedDuringApproval
	}
	if answer.Scope != "" && slices.Contains(decision.Scopes, answer.Scope) {
		addGrant(h.deps.Ledger, grant, caller, answer.Scope)
	}
	return again, nil
}
