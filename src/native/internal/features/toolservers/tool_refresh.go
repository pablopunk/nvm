package toolservers

import (
	"context"
	"fmt"
)

// refreshUnnotifiedTools lists the tools of a server that cannot tell the host its tools changed (an HTTP server, or
// one that does not announce tools/list_changed) again before a call is checked and asked about, records the fresh
// list, and drops every grant bound to a definition that is no longer listed. A server that notifies keeps its list:
// toolsChanged retires it when it changes.
func (h *Host) refreshUnnotifiedTools(ctx context.Context, started Started) (Started, error) {
	h.mu.Lock()
	gen := started.generation
	session := gen.session
	h.mu.Unlock()
	if session == nil || session.notifiesToolChanges() {
		return started, nil
	}
	refusalsBefore := h.unauthorizedCount(gen)
	tools, err := session.listTools(ctx)
	if err != nil && h.unauthorizedCount(gen) > refusalsBefore {
		return Started{}, ErrNeedsSignIn
	}
	if err != nil {
		return Started{}, err
	}
	h.mu.Lock()
	if gen.state == generationReady {
		gen.tools = append([]ToolDefinition(nil), tools...)
		if h.generations[gen.serverID] == gen {
			h.known[gen.serverID] = knownTools{launch: gen.launch, key: gen.key, tools: append([]ToolDefinition(nil), tools...)}
		}
	}
	h.mu.Unlock()
	h.dropGrantsOfUnlistedDefinitions(started.ServerID, tools)
	started.Tools = tools
	return started, nil
}

// dropGrantsOfUnlistedDefinitions removes the server's grants whose tool definition the server no longer lists, in the
// same critical section as every other grant change.
func (h *Host) dropGrantsOfUnlistedDefinitions(serverID string, tools []ToolDefinition) {
	h.grantsMu.Lock()
	defer h.grantsMu.Unlock()
	listed := map[string]bool{}
	for _, tool := range tools {
		listed[tool.Name+"\x00"+tool.Fingerprint()] = true
	}
	grants := h.deps.Ledger.Grants(serverID)
	kept := make([]Grant, 0, len(grants))
	for _, grant := range grants {
		if listed[grant.Tool+"\x00"+grant.ToolFingerprint] {
			kept = append(kept, grant)
		}
	}
	if len(kept) != len(grants) {
		h.deps.Ledger.SetGrants(serverID, kept)
	}
}

// checkDefinitionStill runs once the call holds its dispatch slot, right before it is sent: a server that cannot notify
// is listed again, and the definition the host records now must be the one the call was checked and asked about.
func (h *Host) checkDefinitionStill(ctx context.Context, started Started, asked ToolDefinition) error {
	current, err := h.refreshUnnotifiedTools(ctx, started)
	if err != nil {
		return err
	}
	tool, ok := current.generation.recordedTool(asked.Name)
	if !ok || tool.Fingerprint() != asked.Fingerprint() {
		return fmt.Errorf("%w: just before the call was sent", ErrToolChanged)
	}
	return nil
}
