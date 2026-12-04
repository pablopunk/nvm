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
	ErrToolChanged             = errors.New("the tool changed since it was found")
	errNoAskerForInteractiveUI = errors.New("no one can answer the question")
)

// ToolRef names one tool of one server. Fingerprint, when set, is the Fingerprint of the scrubbed definition the caller
// found, as CatalogTools listed it: a call to a tool whose definition changed since is refused.
type ToolRef struct {
	ServerID    string
	Tool        string
	Fingerprint string
}

// Question is what the host asks the user before a call: host data only, never server text as wording. Tool is the
// definition scrubbed of the credentials the server is lent.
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

// Invoke is the only way to call an MCP tool. It prepares the server without side effects and refuses a caller the
// policy refuses before anything starts. It then starts the server, applies the policy with the listed tool, asks
// when the policy says so, rechecks everything after the question, and dispatches; a call that waited for a slot
// is checked against the grants again when it gets one. The answer and every error are scrubbed of the credentials
// the server is lent.
func (h *Host) Invoke(ctx context.Context, caller Caller, ref ToolRef, arguments json.RawMessage) (ToolResult, error) {
	prepared, err := h.prepare(ctx, ref.ServerID)
	if err != nil {
		return ToolResult{}, err
	}
	result, err := h.invokePrepared(ctx, caller, ref, arguments, prepared)
	if err != nil {
		return ToolResult{}, scrubError(err, prepared.secrets)
	}
	return scrubResult(result, prepared.secrets), nil
}

func (h *Host) invokePrepared(ctx context.Context, caller Caller, ref ToolRef, arguments json.RawMessage, prepared preparedStart) (ToolResult, error) {
	early := grantContext{serverID: ref.ServerID, tool: ToolDefinition{Name: ref.Tool}, launchFingerprint: prepared.launch, bindingsFingerprint: prepared.bindings}
	if decision := Decide(caller, mayHaveGrant(h.deps.Ledger, early, caller)); decision.Outcome == OutcomeRefuse {
		return ToolResult{}, fmt.Errorf("%w: %s", ErrCallRefused, decision.Reason)
	}
	started, err := h.launch(ctx, prepared)
	if err != nil {
		return ToolResult{}, err
	}
	tool, err := availableTool(started, ref.Tool)
	if err != nil {
		return ToolResult{}, err
	}
	if ref.Fingerprint != "" && scrubbedDefinition(tool, prepared.secrets).Fingerprint() != ref.Fingerprint {
		return ToolResult{}, ErrToolChanged
	}
	if err := validateArguments(tool, arguments); err != nil {
		return ToolResult{}, err
	}
	grant := grantContext{serverID: ref.ServerID, tool: tool, launchFingerprint: started.LaunchFingerprint, bindingsFingerprint: started.BindingsFingerprint}
	decision := Decide(caller, hasGrant(h.deps.Ledger, grant, caller))
	needsGrant := decision.Outcome == OutcomeRun
	switch decision.Outcome {
	case OutcomeRefuse:
		return ToolResult{}, fmt.Errorf("%w: %s", ErrCallRefused, decision.Reason)
	case OutcomeAsk, OutcomeAskDisclosure:
		question := Question{Caller: caller, ServerID: grant.serverID, Tool: scrubbedDefinition(grant.tool, prepared.secrets), Decision: decision}
		if started, needsGrant, err = h.askThenRecheck(ctx, question, started, grant); err != nil {
			return ToolResult{}, err
		}
	}
	return started.generation.call(ctx, ref.Tool, arguments, func() error {
		if err := h.checkLiveIdentity(started); err != nil {
			return err
		}
		if needsGrant && !hasGrant(h.deps.Ledger, grant, caller) {
			return fmt.Errorf("%w: the grant was revoked", ErrCallRefused)
		}
		return nil
	})
}

// checkLiveIdentity compares the ledger as it is now with the approval and bindings the call was admitted under, so a
// call that waited for a slot never runs on a launch or a credential that changed meanwhile.
func (h *Host) checkLiveIdentity(started Started) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.liveIdentityLocked(started.ServerID, started.LaunchFingerprint, started.BindingsFingerprint)
}

func availableTool(started Started, name string) (ToolDefinition, error) {
	tool, ok := started.Tool(name)
	if !ok {
		return ToolDefinition{}, fmt.Errorf("%w: %q", ErrUnknownTool, name)
	}
	if tool.Unavailable != "" {
		return ToolDefinition{}, fmt.Errorf("%w: %s", ErrToolUnavailable, tool.Unavailable)
	}
	return tool, nil
}

// askThenRecheck asks the user, stores a grant for a lasting answer, and then starts over: the config, approval,
// bindings and tool definition must be exactly those the question showed. It reports whether the call now rests on
// a stored grant.
func (h *Host) askThenRecheck(ctx context.Context, question Question, started Started, grant grantContext) (Started, bool, error) {
	if h.deps.Asker == nil {
		return Started{}, false, fmt.Errorf("%w: %v", ErrCallRefused, errNoAskerForInteractiveUI)
	}
	caller, decision := question.Caller, question.Decision
	answer, err := h.deps.Asker.Ask(ctx, question)
	if err != nil {
		return Started{}, false, err
	}
	if !answer.Allowed {
		return Started{}, false, fmt.Errorf("%w: the user declined", ErrCallRefused)
	}
	again, err := h.Start(ctx, grant.serverID)
	if err != nil {
		return Started{}, false, err
	}
	tool, err := availableTool(again, grant.tool.Name)
	if err != nil {
		return Started{}, false, err
	}
	if again.LaunchFingerprint != started.LaunchFingerprint || again.BindingsFingerprint != started.BindingsFingerprint ||
		tool.Fingerprint() != grant.tool.Fingerprint() {
		return Started{}, false, ErrChangedDuringApproval
	}
	if answer.Scope != "" && slices.Contains(decision.Scopes, answer.Scope) {
		addGrant(h.deps.Ledger, grant, caller, answer.Scope)
		return again, true, nil
	}
	return again, false, nil
}
