package toolservers

import (
	"encoding/json"
	"sort"
)

// cachedOverview is the last fresh overview of one server and the entry it was computed from.
type cachedOverview struct {
	key      string
	overview ServerOverview
}

// overviewKey names an entry as the cached overview depends on it: what it launches and whether it is disabled.
func overviewKey(serverID string, raw json.RawMessage) string {
	key := entryHash(serverID, raw)
	if server, err := parseServer(serverID, raw); err == nil && server.Disabled {
		key += "/disabled"
	}
	return key
}

// CachedOverview describes every configured server from the last fresh overview, without resolving programs, hashing
// files or reading the keychain, so the list paints at once. A server that changed since, or was never looked at,
// shows as checking until Overview refreshes it. Approval and launch still check the fresh plan.
func (h *Host) CachedOverview() ([]ServerOverview, error) {
	entries, err := h.deps.File.serverEntries()
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(entries))
	for serverID := range entries {
		ids = append(ids, serverID)
	}
	sort.Strings(ids)
	h.mu.Lock()
	defer h.mu.Unlock()
	overviews := make([]ServerOverview, 0, len(ids))
	for _, serverID := range ids {
		raw := entries[serverID]
		if cached, ok := h.overviews[serverID]; ok && cached.key == overviewKey(serverID, raw) {
			overviews = append(overviews, cached.overview)
			continue
		}
		overviews = append(overviews, checkingOverview(serverID, raw))
	}
	return overviews, nil
}

func checkingOverview(serverID string, raw json.RawMessage) ServerOverview {
	overview := ServerOverview{ID: serverID, Status: StatusChecking}
	if server, err := parseServer(serverID, raw); err == nil {
		overview.Transport, overview.Summary = server.Transport, configSummary(server)
	}
	return overview
}
