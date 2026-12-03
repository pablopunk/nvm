package toolservers

import "errors"

// Launch and credential refusals. Each one starts nothing and lends nothing.
var (
	ErrNotApproved          = errors.New("the server has no launch approval")
	ErrChangedSinceApproval = errors.New("the server changed since approval")
	ErrNeedsBinding         = errors.New("the server needs a credential binding")
	ErrNeedsCredential      = errors.New("the server needs a credential")
	ErrNoSuchCredentialSlot = errors.New("the server has no such credential slot")
	ErrCredentialChanged    = errors.New("the credential changed since it was bound")
)

// ApproveLaunch records plan's fingerprint as the server's approved launch. It neither keeps nor lends credentials:
// bindings name the fingerprint they were made for, so after a change each needs a fresh binding.
func ApproveLaunch(ledger Ledger, plan LaunchPlan, source ApprovalSource) {
	ledger.SetLaunchApproval(LaunchApproval{ServerID: plan.ServerID, Fingerprint: plan.Fingerprint(), Source: source})
}

// RecordHandEdit approves the plan of a server the user changed by editing mcp.json. The edit is the user's choice, so
// it needs no prompt, but no stored credential is lent to the changed plan until the user binds it again.
func RecordHandEdit(ledger Ledger, plan LaunchPlan) {
	ApproveLaunch(ledger, plan, ApprovedByHandEdit)
}

func checkLaunchApproval(ledger Ledger, plan LaunchPlan) error {
	approval, ok := ledger.LaunchApproval(plan.ServerID)
	if !ok {
		return ErrNotApproved
	}
	if approval.Fingerprint != plan.Fingerprint() {
		return ErrChangedSinceApproval
	}
	return nil
}
