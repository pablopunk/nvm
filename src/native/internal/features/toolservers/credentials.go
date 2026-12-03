package toolservers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// BindCredential lends the reference's current keychain item to one sink of plan, for plan's fingerprint only. The
// binding records the item's revision, so a later rotation is noticed instead of lent under an old grant.
func BindCredential(ledger Ledger, keychain platform.Keychain, plan LaunchPlan, sink Sink, reference Reference) error {
	if !planUsesReference(plan, sink, reference) {
		return fmt.Errorf("%w: %s in %s %q", ErrNoSuchCredentialSlot, reference, sink.Kind, sink.Name)
	}
	item, err := readCredentialItem(keychain, keychainAccount(plan.ServerID, reference))
	if err != nil {
		return err
	}
	bind(ledger, plan, sink, reference, item.Revision)
	return nil
}

func bind(ledger Ledger, plan LaunchPlan, sink Sink, reference Reference, revision string) {
	binding := CredentialBinding{
		ServerID: plan.ServerID, Fingerprint: plan.Fingerprint(), Sink: sink, Reference: reference, Revision: revision,
	}
	kept := []CredentialBinding{binding}
	for _, existing := range ledger.CredentialBindings(plan.ServerID) {
		if existing.Sink != sink || existing.Reference != reference {
			kept = append(kept, existing)
		}
	}
	ledger.SetCredentialBindings(plan.ServerID, kept)
}

// StoreCredential publishes a new value for reference and binds it to sink of plan. Every other sink of plan bound
// to the same reference moves to the new revision too. Only the host's secret-entry action calls it; the value never
// crosses a process boundary. Host.RotateCredential also retires the running generation.
func StoreCredential(keychain platform.Keychain, ledger Ledger, plan LaunchPlan, sink Sink, reference Reference, value []byte) error {
	if !planUsesReference(plan, sink, reference) {
		return fmt.Errorf("%w: %s in %s %q", ErrNoSuchCredentialSlot, reference, sink.Kind, sink.Name)
	}
	revision, err := publishCredentialItem(keychain, keychainAccount(plan.ServerID, reference), value)
	if err != nil {
		return err
	}
	fingerprint := plan.Fingerprint()
	for _, existing := range ledger.CredentialBindings(plan.ServerID) {
		if existing.Reference == reference && existing.Fingerprint == fingerprint {
			bind(ledger, plan, existing.Sink, reference, revision)
		}
	}
	bind(ledger, plan, sink, reference, revision)
	return nil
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
// server, this fingerprint and this sink, and the stored item must still carry the revision the binding was made for.
// The bindings are one snapshot, the same one the generation's bindings fingerprint is computed from.
// It also returns every value it read and every sink value it built, so server output can be scrubbed of them.
func resolveCredentials(bindings []CredentialBinding, keychain platform.Keychain, plan LaunchPlan) (map[Sink]string, []string, error) {
	fingerprint := plan.Fingerprint()
	resolved := map[Sink]string{}
	var secrets []string
	for _, slot := range plan.Credentials {
		values := map[Reference]string{}
		for _, reference := range slot.References {
			binding, ok := findBinding(bindings, plan.ServerID, fingerprint, slot.Sink, reference)
			if !ok {
				return nil, nil, fmt.Errorf("%w: %s for %s %q", ErrNeedsBinding, reference, slot.Sink.Kind, slot.Sink.Name)
			}
			item, err := readCredentialItem(keychain, keychainAccount(plan.ServerID, reference))
			if err != nil {
				return nil, nil, err
			}
			if item.Revision != binding.Revision {
				return nil, nil, fmt.Errorf("%w: %s", ErrCredentialChanged, reference)
			}
			values[reference] = item.Value
			secrets = append(secrets, item.Value)
		}
		resolved[slot.Sink] = substituteReferences(slot.Template, values)
		secrets = append(secrets, resolved[slot.Sink])
	}
	return resolved, secrets, nil
}

func findBinding(bindings []CredentialBinding, serverID, fingerprint string, sink Sink, reference Reference) (CredentialBinding, bool) {
	for _, binding := range bindings {
		if binding.ServerID == serverID && binding.Fingerprint == fingerprint && binding.Sink == sink && binding.Reference == reference {
			return binding, true
		}
	}
	return CredentialBinding{}, false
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
