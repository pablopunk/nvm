package toolservers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// entryHash identifies one mcp.json entry as written.
func entryHash(raw json.RawMessage) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// RecordHandEdits approves the plan of every entry of mcp.json that changed since the host last saw it: the user
// edited it by hand, which is their choice. An entry that is unchanged keeps its approval as it is, so a program
// replaced at the same path stays "Changed since approval" until the user approves it. An entry whose plan cannot be
// computed yet is looked at again next time. No credential is lent to an approved hand edit until the user binds it.
func (h *Host) RecordHandEdits(ctx context.Context) {
	entries, err := h.deps.File.serverEntries()
	if err != nil {
		return
	}
	for serverID, raw := range entries {
		hash := entryHash(raw)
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

// markSeen records the entries the host itself just wrote, so they are not taken for hand edits.
func (h *Host) markSeen(serverIDs ...string) {
	entries, err := h.deps.File.serverEntries()
	if err != nil {
		return
	}
	for _, serverID := range serverIDs {
		if raw, ok := entries[serverID]; ok {
			h.deps.Ledger.SetSeenEntry(serverID, entryHash(raw))
		}
	}
}
