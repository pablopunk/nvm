package toolservers

import "context"

// CatalogTools returns a server's tools for a chat's turn catalog, scrubbed of the credentials the server is lent. It
// checks the approval and the bindings first, as every start does, then answers from the list the server's last ready
// generation of this launch plan gave; only when none is known does it start the server through Start and list them.
// Errors are scrubbed the same way.
func (h *Host) CatalogTools(ctx context.Context, serverID string) ([]ToolDefinition, error) {
	prepared, err := h.prepare(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if tools, known := h.knownToolsOfLaunch(serverID, prepared.launch); known {
		return scrubTools(tools, prepared.secrets), nil
	}
	started, err := h.launch(ctx, prepared)
	if err != nil {
		return nil, scrubError(err, prepared.secrets)
	}
	return scrubTools(started.Tools, prepared.secrets), nil
}

// knownToolsOfLaunch is the tool list the server's last ready generation gave, when that generation ran launch.
func (h *Host) knownToolsOfLaunch(serverID, launch string) ([]ToolDefinition, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	known, ok := h.known[serverID]
	if !ok || known.launch != launch {
		return nil, false
	}
	return append([]ToolDefinition(nil), known.tools...), true
}
