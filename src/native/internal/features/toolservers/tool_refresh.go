package toolservers

import "context"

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
	tools, err := session.listTools(ctx)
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

// dropGrantsOfUnlistedDefinitions removes the server's grants whose tool definition the server no longer lists.
func (h *Host) dropGrantsOfUnlistedDefinitions(serverID string, tools []ToolDefinition) {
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
