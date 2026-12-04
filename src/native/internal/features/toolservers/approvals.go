package toolservers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// Launch and credential refusals. Each one starts nothing and lends nothing.
var (
	ErrNotApproved          = errors.New("the server has no launch approval")
	ErrChangedSinceApproval = errors.New("the server changed since approval")
	ErrNeedsBinding         = errors.New("the server needs a credential binding")
	ErrNeedsCredential      = errors.New("the server needs a credential")
	ErrNoSuchCredentialSlot = errors.New("the server has no such credential slot")
	ErrCredentialChanged    = errors.New("the credential changed since it was bound")
	ErrCredentialRotating   = errors.New("a credential of the server is being replaced; try again in a moment")
)

// A launch approval has two parts.
//
// The program identity (IdentityFingerprint) is what runs or is reached: the resolved executable with its file
// identity, bytes and interpreters, or the exact endpoint. The accepted config (LaunchApproval.Fingerprint) is the whole
// plan: that identity plus argv, folder, env, headers and credential sinks.
//
// A server id with no record at all is accepted as it is when it is first seen, identity included: the user wrote it in
// mcp.json, and a hand edit needs no prompt (owner decision). From then on the identity changes only through an explicit
// user approval that names the plan the user saw (Approve in the palette, Save of an import preview). Edits by hand or
// in the palette, refreshes and imports only update the accepted config, and only while the plan keeps the approved
// identity, so a replaced executable or a new endpoint stays "Changed since approval". An id an import is writing is
// pending its explicit approval and a removed id keeps a tombstone; neither is ever accepted on first sight.

// IdentityFingerprint hashes what a plan runs or reaches: the server, its transport, the resolved program identity and
// the exact request target.
func (p LaunchPlan) IdentityFingerprint() string {
	encoded, _ := json.Marshal(struct {
		ServerID  string                     `json:"serverId"`
		Transport Transport                  `json:"transport"`
		Program   *platform.ProgramIdentity  `json:"program,omitempty"`
		Target    *platform.ToolServerTarget `json:"target,omitempty"`
	}{p.ServerID, p.Transport, p.Program, p.Target})
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// ApproveLaunch is the explicit user approval of plan: its identity and its config. Callers pass the plan the user was
// shown, rechecked just before. It neither keeps nor lends credentials: bindings name the fingerprint they were made
// for, so after a change each needs a fresh binding.
func ApproveLaunch(ledger Ledger, plan LaunchPlan, source ApprovalSource) {
	ledger.SetLaunchApproval(LaunchApproval{
		ServerID: plan.ServerID, Identity: plan.IdentityFingerprint(), Fingerprint: plan.Fingerprint(), Source: source,
		Revision: randomSuffix(),
	})
}

// RecordHandEdit accepts a plan the user wrote by hand or in the palette. While the ledger recovers it accepts nothing:
// every server then needs the user's explicit approval. Otherwise an id with no record is accepted on first sight,
// identity included. Otherwise its config is accepted only while the plan keeps the approved identity: a pending
// import, a tombstone of another program or a replaced executable records nothing and stays waiting for approval. It
// reports whether it accepted. No stored credential is lent to a changed plan until the user binds it again.
func RecordHandEdit(ledger Ledger, plan LaunchPlan) bool {
	if !ledger.FirstSightAllowed() {
		return false
	}
	approval, ok := ledger.LaunchApproval(plan.ServerID)
	if !ok {
		ApproveLaunch(ledger, plan, ApprovedByHandEdit)
		return true
	}
	if approval.Pending || approval.Identity == "" || approval.Identity != plan.IdentityFingerprint() {
		return false
	}
	if approval.Fingerprint != plan.Fingerprint() || approval.Removed {
		approval.Fingerprint, approval.Source, approval.Removed = plan.Fingerprint(), ApprovedByHandEdit, false
		approval.Revision = randomSuffix()
		ledger.SetLaunchApproval(approval)
	}
	return true
}

// markImportPending records the ids an import is about to write as pending its explicit approval, with the plan the
// preview showed, and makes that durable before mcp.json holds them, so no refresh accepts them on first sight, not even
// after a crash. A tombstone keeps its earlier identity. It returns the records it replaced, for restorePending. It runs
// under the approval lock.
func markImportPending(ledger Ledger, preview ImportPreview) (map[string]*LaunchApproval, error) {
	previous := map[string]*LaunchApproval{}
	for _, server := range preview.Servers {
		pending := LaunchApproval{ServerID: server.ID, Source: ApprovedByImport}
		if earlier, ok := ledger.LaunchApproval(server.ID); ok {
			kept := earlier
			previous[server.ID] = &kept
			pending.Identity = earlier.Identity
		} else {
			previous[server.ID] = nil
		}
		pending.Pending = true
		if server.Plan != nil {
			pending.Fingerprint = server.Plan.Fingerprint()
		}
		ledger.SetLaunchApproval(pending)
	}
	if err := ledger.Persist(); err != nil {
		restorePending(ledger, previous)
		return nil, err
	}
	return previous, nil
}

// restorePending puts back the records an import marked pending, when it stopped before writing mcp.json.
func restorePending(ledger Ledger, previous map[string]*LaunchApproval) {
	for serverID, earlier := range previous {
		if earlier == nil {
			ledger.RemoveLaunchApproval(serverID)
		} else {
			ledger.SetLaunchApproval(*earlier)
		}
	}
	_ = ledger.Persist()
}

// endRecoveryWhenApproved ends the ledger's recovery once mcp.json lists servers and every one of them is approved for
// the plan it has now, which in recovery only the user's explicit approvals give. A server whose plan cannot be computed,
// and an empty or missing config, keep the ledger in recovery.
func endRecoveryWhenApproved(ledger Ledger, config Config, plans map[string]LaunchPlan) {
	if ledger.FirstSightAllowed() || len(config.Servers) == 0 {
		return
	}
	for _, server := range config.Servers {
		plan, planned := plans[server.ID]
		if !planned || checkLaunchApproval(ledger, plan) != nil {
			return
		}
	}
	ledger.EndRecovery()
}

func checkLaunchApproval(ledger Ledger, plan LaunchPlan) error {
	approval, ok := ledger.LaunchApproval(plan.ServerID)
	if !ok || approval.Identity == "" || approval.Pending {
		return ErrNotApproved
	}
	if approval.Identity != plan.IdentityFingerprint() || approval.Fingerprint != plan.Fingerprint() {
		return ErrChangedSinceApproval
	}
	return nil
}
