package toolservers

import "context"

// RecordHandEdits accepts the config of every server whose entry the user changed, by hand or in the palette, while it
// keeps the approved program identity (see RecordHandEdit). It never approves an identity: a new server, a replaced
// executable or a new endpoint stays waiting for the user's explicit approval. It runs under the approval lock, so it
// is ordered with explicit approvals and import saves.
func (h *Host) RecordHandEdits(ctx context.Context) {
	h.approvalMu.Lock()
	defer h.approvalMu.Unlock()
	config, err := h.deps.File.Read()
	if err != nil {
		return
	}
	for _, server := range config.Servers {
		if server.Unavailable != "" {
			continue
		}
		plan, err := BuildLaunchPlan(ctx, h.deps.Programs, server)
		if err != nil {
			continue
		}
		RecordHandEdit(h.deps.Ledger, plan)
	}
}
