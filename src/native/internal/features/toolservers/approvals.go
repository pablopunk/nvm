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
)

// A launch approval has two parts.
//
// The program identity (IdentityFingerprint) is what runs or is reached: the resolved executable with its file
// identity, bytes and interpreters, or the exact endpoint. Only an explicit user approval writes it, and that approval
// names the plan the user saw: Approve in the palette, or Save of an import preview.
//
// The accepted config (LaunchApproval.Fingerprint) is the whole plan: that identity plus argv, folder, env, headers and
// credential sinks. Edits the user makes by hand or in the palette are accepted without a prompt, but only while the
// plan keeps the approved identity. Nothing but an explicit approval ever moves the identity, so a replaced executable or
// a new endpoint stays "Changed since approval" whatever else happens to the entry.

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
	})
}

// RecordHandEdit accepts the config of a plan the user changed by editing mcp.json or the entry in the palette. The edit
// is the user's choice, so it needs no prompt, but it is accepted only while the plan keeps the approved program
// identity; otherwise nothing is recorded and the server stays changed since approval. It reports whether it accepted.
// No stored credential is lent to the changed plan until the user binds it again.
func RecordHandEdit(ledger Ledger, plan LaunchPlan) bool {
	approval, ok := ledger.LaunchApproval(plan.ServerID)
	if !ok || approval.Identity == "" || approval.Identity != plan.IdentityFingerprint() {
		return false
	}
	if approval.Fingerprint != plan.Fingerprint() {
		approval.Fingerprint, approval.Source = plan.Fingerprint(), ApprovedByHandEdit
		ledger.SetLaunchApproval(approval)
	}
	return true
}

func checkLaunchApproval(ledger Ledger, plan LaunchPlan) error {
	approval, ok := ledger.LaunchApproval(plan.ServerID)
	if !ok || approval.Identity == "" {
		return ErrNotApproved
	}
	if approval.Identity != plan.IdentityFingerprint() || approval.Fingerprint != plan.Fingerprint() {
		return ErrChangedSinceApproval
	}
	return nil
}
