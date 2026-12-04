package toolservers

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// Catalog is a server's tools as a chat turn may see them, scrubbed of the credentials the server is lent, with the
// identity they were listed under: the launch fingerprint and the credential bindings with their revisions. A call
// names that identity, and the host refuses it when any part has changed.
type Catalog struct {
	ServerID            string
	LaunchFingerprint   string
	BindingsFingerprint string
	Tools               []ToolDefinition
}

// Source names where the catalog's data came from: one server under one launch plan and one set of credentials. A
// replaced program or endpoint under the same server id, or a rotated credential, is another source.
func (c Catalog) Source() string {
	return SourceOf(c.ServerID, c.LaunchFingerprint, c.BindingsFingerprint)
}

// SourceOf names the source of data a server returned under launch and bindings.
func SourceOf(serverID, launch, bindings string) string {
	return fmt.Sprintf("mcp:%q:%s:%s", serverID, launch, bindings)
}

// ServerOfSource is the server id a SourceOf name holds, or false for a name SourceOf did not write.
func ServerOfSource(source string) (string, bool) {
	rest, isMCP := strings.CutPrefix(source, "mcp:")
	if !isMCP {
		return "", false
	}
	quoted, err := strconv.QuotedPrefix(rest)
	if err != nil {
		return "", false
	}
	serverID, err := strconv.Unquote(quoted)
	return serverID, err == nil
}

// CatalogTools returns a server's tools for a chat's turn catalog. It checks the approval and the bindings first, as
// every start does, then answers from the list the server's last ready generation of this launch plan and these
// credential revisions gave; only when none is known does it start the server through Start and list them. A server
// whose tool list changed has no known list. Errors are scrubbed of the credentials too.
func (h *Host) CatalogTools(ctx context.Context, serverID string) (Catalog, error) {
	prepared, err := h.prepare(ctx, serverID)
	if err != nil {
		return Catalog{}, err
	}
	catalog := Catalog{ServerID: serverID, LaunchFingerprint: prepared.launch, BindingsFingerprint: prepared.bindings}
	if tools, known := h.knownToolsOfKey(serverID, prepared.key()); known {
		catalog.Tools = scrubTools(tools, h.secretsOf(prepared))
		return catalog, nil
	}
	started, err := h.launch(ctx, prepared)
	if err != nil {
		return Catalog{}, scrubError(err, h.secretsOf(prepared))
	}
	catalog.Tools = scrubTools(started.Tools, h.secretsOf(prepared))
	return catalog, nil
}

// knownToolsOfKey is the tool list the server's last ready generation gave, when it ran under key.
func (h *Host) knownToolsOfKey(serverID, key string) ([]ToolDefinition, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	known, ok := h.known[serverID]
	if !ok || known.key != key {
		return nil, false
	}
	return append([]ToolDefinition(nil), known.tools...), true
}

// toolsChanged is a server's tools/list_changed: the live generation's list and the known list no longer hold, so the
// generation is retired and the next start lists the tools again. A turn reference to an old definition is refused at
// dispatch, and a grant bound to it no longer applies. It runs off the session's own goroutine.
func (h *Host) toolsChanged(gen *generation) {
	h.mu.Lock()
	if known, ok := h.known[gen.serverID]; ok && known.key == gen.key {
		delete(h.known, gen.serverID)
	}
	teardown := func() {}
	if h.generations[gen.serverID] == gen {
		teardown = h.retireServerLocked(gen.serverID)
	}
	h.mu.Unlock()
	teardown()
}
