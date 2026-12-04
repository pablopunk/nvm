package toolservers

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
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

// launchRelevantEntry is what of an entry decides what runs and where credentials go. Formatting, key order, unknown
// keys and the disabled flag are left out, so a rewrite of the document by a save of another server, or a toggle,
// never looks like an edit of this one.
type launchRelevantEntry struct {
	Transport   Transport         `json:"transport"`
	Command     string            `json:"command,omitempty"`
	Args        []string          `json:"args,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	Cwd         string            `json:"cwd,omitempty"`
	URL         string            `json:"url,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Timeout     string            `json:"timeout"`
	Unavailable string            `json:"unavailable,omitempty"`
}

// epochEntryHash identifies a parsed server entry as a credential epoch watches it: what it would launch, its timeout and
// whether it is disabled.
func epochEntryHash(server ServerConfig) string {
	normalized, _ := json.Marshal(struct {
		launchRelevantEntry
		Disabled bool `json:"disabled"`
	}{launchRelevantEntry{
		Transport: server.Transport, Command: server.Command, Args: server.Args, Env: server.Env, Cwd: server.Cwd,
		URL: server.URL, Headers: server.Headers, Timeout: server.Timeout.String(), Unavailable: server.Unavailable,
	}, server.Disabled})
	sum := sha256.Sum256(normalized)
	return hex.EncodeToString(sum[:])
}

// entryHash identifies what one mcp.json entry would launch. An entry the config does not accept is identified by its
// compacted JSON.
func entryHash(serverID string, raw json.RawMessage) string {
	var normalized []byte
	if server, err := parseServer(serverID, raw); err == nil {
		normalized, _ = json.Marshal(launchRelevantEntry{
			Transport: server.Transport, Command: server.Command, Args: server.Args, Env: server.Env, Cwd: server.Cwd,
			URL: server.URL, Headers: server.Headers, Timeout: server.Timeout.String(), Unavailable: server.Unavailable,
		})
	} else {
		var compact bytes.Buffer
		if json.Compact(&compact, raw) == nil {
			normalized = compact.Bytes()
		} else {
			normalized = raw
		}
	}
	sum := sha256.Sum256(normalized)
	return hex.EncodeToString(sum[:])
}
