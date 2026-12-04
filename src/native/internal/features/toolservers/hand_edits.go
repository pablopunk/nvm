package toolservers

import "context"

// RecordHandEdits accepts what the user wrote in mcp.json (see RecordHandEdit): a server id seen for the first time as
// it is, and the config of an approved server while it keeps its program identity. A replaced executable, a new
// endpoint, a pending import or a tombstone stays waiting for the user's explicit approval. It runs under the approval
// lock, so it is ordered with explicit approvals and import saves. Every entry it reads is seen by its credential epoch,
// so any edit (a timeout included, or back to an earlier entry) makes a sign-in made before it stale.
func (h *Host) RecordHandEdits(ctx context.Context) {
	h.approvalMu.Lock()
	defer h.approvalMu.Unlock()
	config, err := h.deps.File.Read()
	if err != nil {
		return
	}
	plans := map[string]LaunchPlan{}
	for _, server := range config.Servers {
		h.credentialEpoch(server)
		if server.Unavailable != "" {
			continue
		}
		plan, err := BuildLaunchPlan(ctx, h.deps.Programs, server)
		if err != nil {
			continue
		}
		plans[server.ID] = plan
		RecordHandEdit(h.deps.Ledger, plan)
	}
	endRecoveryWhenApproved(h.deps.Ledger, config, plans)
}
