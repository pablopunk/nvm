package toolservers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// KeychainService names every keychain item of a tool server credential. The account is "<server-id>/<slot>" for a
// secret and "<server-id>/env:<NAME>" for a bound environment variable.
const KeychainService = "Nevermind MCP"

// Launch and credential refusals. Each one starts nothing and lends nothing.
var (
	ErrNotApproved          = errors.New("the server has no launch approval")
	ErrChangedSinceApproval = errors.New("the server changed since approval")
	ErrNeedsBinding         = errors.New("the server needs a credential binding")
	ErrNeedsCredential      = errors.New("the server needs a credential")
	ErrNoSuchCredentialSlot = errors.New("the server has no such credential slot")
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

// BindCredential lends reference to one sink of plan, for plan's fingerprint only, under a new revision.
func BindCredential(ledger Ledger, plan LaunchPlan, sink Sink, reference Reference) error {
	if !planUsesReference(plan, sink, reference) {
		return fmt.Errorf("%w: %s in %s %q", ErrNoSuchCredentialSlot, reference, sink.Kind, sink.Name)
	}
	binding := CredentialBinding{
		ServerID: plan.ServerID, Fingerprint: plan.Fingerprint(), Sink: sink, Reference: reference, Revision: randomSuffix(),
	}
	kept := []CredentialBinding{binding}
	for _, existing := range ledger.CredentialBindings(plan.ServerID) {
		if existing.Sink != sink || existing.Reference != reference {
			kept = append(kept, existing)
		}
	}
	ledger.SetCredentialBindings(plan.ServerID, kept)
	return nil
}

// StoreCredential writes a value for reference to the keychain and binds it to sink of plan. Only the host's
// secret-entry action calls it; the value never crosses a process boundary.
func StoreCredential(keychain platform.Keychain, ledger Ledger, plan LaunchPlan, sink Sink, reference Reference, value []byte) error {
	if !planUsesReference(plan, sink, reference) {
		return fmt.Errorf("%w: %s in %s %q", ErrNoSuchCredentialSlot, reference, sink.Kind, sink.Name)
	}
	if err := keychain.Set(KeychainService, keychainAccount(plan.ServerID, reference), value); err != nil {
		return err
	}
	return BindCredential(ledger, plan, sink, reference)
}

func keychainAccount(serverID string, reference Reference) string {
	if reference.Kind == ReferenceEnv {
		return serverID + "/env:" + reference.Name
	}
	return serverID + "/" + reference.Name
}

func planUsesReference(plan LaunchPlan, sink Sink, reference Reference) bool {
	for _, slot := range plan.Credentials {
		if slot.Sink != sink {
			continue
		}
		for _, used := range slot.References {
			if used == reference {
				return true
			}
		}
	}
	return false
}

// resolveCredentials returns the value of every credential sink of plan. Each reference needs a binding to this
// server, this fingerprint and this sink, and a stored value.
func resolveCredentials(ledger Ledger, keychain platform.Keychain, plan LaunchPlan) (map[Sink]string, error) {
	fingerprint := plan.Fingerprint()
	bindings := ledger.CredentialBindings(plan.ServerID)
	resolved := map[Sink]string{}
	for _, slot := range plan.Credentials {
		values := map[Reference]string{}
		for _, reference := range slot.References {
			if !hasBinding(bindings, plan.ServerID, fingerprint, slot.Sink, reference) {
				return nil, fmt.Errorf("%w: %s for %s %q", ErrNeedsBinding, reference, slot.Sink.Kind, slot.Sink.Name)
			}
			value, err := keychain.Get(KeychainService, keychainAccount(plan.ServerID, reference))
			if errors.Is(err, platform.ErrNotFound) {
				return nil, fmt.Errorf("%w: %s", ErrNeedsCredential, reference)
			}
			if err != nil {
				return nil, err
			}
			values[reference] = string(value)
		}
		resolved[slot.Sink] = substituteReferences(slot.Template, values)
	}
	return resolved, nil
}

func hasBinding(bindings []CredentialBinding, serverID, fingerprint string, sink Sink, reference Reference) bool {
	for _, binding := range bindings {
		if binding.ServerID == serverID && binding.Fingerprint == fingerprint && binding.Sink == sink && binding.Reference == reference {
			return true
		}
	}
	return false
}

// bindingsFingerprint hashes the bindings that apply to one launch fingerprint. A grant binds it, so rebinding a
// credential drops the grants made under the old binding.
func bindingsFingerprint(bindings []CredentialBinding, launchFingerprint string) string {
	var applying []CredentialBinding
	for _, binding := range bindings {
		if binding.Fingerprint == launchFingerprint {
			applying = append(applying, binding)
		}
	}
	sort.Slice(applying, func(i, j int) bool { return bindingSortKey(applying[i]) < bindingSortKey(applying[j]) })
	encoded, _ := json.Marshal(applying)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func bindingSortKey(binding CredentialBinding) string {
	return string(binding.Sink.Kind) + "\x00" + binding.Sink.Name + "\x00" + binding.Reference.String() + "\x00" + binding.Revision
}
