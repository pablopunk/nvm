package toolservers

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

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

// RecordHandEdits approves the plan of every entry of mcp.json whose launch-relevant config changed since the host last
// saw it: the user edited it by hand, which is their choice. An entry that is unchanged keeps its approval as it is,
// so a program replaced at the same path stays "Changed since approval" until the user approves it. An entry whose
// plan cannot be computed yet is looked at again next time. No credential is lent to an approved hand edit until the
// user binds it.
func (h *Host) RecordHandEdits(ctx context.Context) {
	entries, err := h.deps.File.serverEntries()
	if err != nil {
		return
	}
	for serverID, raw := range entries {
		hash := entryHash(serverID, raw)
		if seen, ok := h.deps.Ledger.SeenEntry(serverID); ok && seen == hash {
			continue
		}
		server, err := parseServer(serverID, raw)
		if err != nil || server.Unavailable != "" {
			continue
		}
		plan, err := BuildLaunchPlan(ctx, h.deps.Programs, server)
		if err != nil {
			continue
		}
		RecordHandEdit(h.deps.Ledger, plan)
		h.deps.Ledger.SetSeenEntry(serverID, hash)
		h.ResetFailures(serverID)
	}
}

// markCommitted records entries the host itself just wrote, from the committed document, so they are not taken for
// hand edits.
func (h *Host) markCommitted(entries map[string]json.RawMessage, serverIDs ...string) {
	for _, serverID := range serverIDs {
		if raw, ok := entries[serverID]; ok {
			h.deps.Ledger.SetSeenEntry(serverID, entryHash(serverID, raw))
		}
	}
}

// markSeen records entries as the file holds them now. It only ever withholds an approval: an edit made meanwhile
// is recorded as seen and so is not approved without the user.
func (h *Host) markSeen(serverIDs ...string) {
	entries, err := h.deps.File.serverEntries()
	if err != nil {
		return
	}
	h.markCommitted(entries, serverIDs...)
}
