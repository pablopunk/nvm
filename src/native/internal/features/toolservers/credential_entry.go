package toolservers

import (
	"context"
	"fmt"
)

// SecretTarget is what the secret-entry prompt was opened for: one reference of one server and the row's plan token
// (PlanToken: the plan and timeout shown). The prompt holds it host-side; it never crosses a process boundary with a
// value.
type SecretTarget struct {
	ServerID    string
	Reference   Reference
	Token       string
	Destination string
}

// OpenSecretEntry checks that the server's current plan is the one the user was shown and uses reference in a
// credential sink, and returns the target the prompt submits to.
func (h *Host) OpenSecretEntry(ctx context.Context, serverID, shownPlan string, reference Reference) (SecretTarget, error) {
	plan, err := h.planMatching(ctx, serverID, shownPlan)
	if err != nil {
		return SecretTarget{}, err
	}
	if len(sinksUsing(plan, reference)) == 0 {
		return SecretTarget{}, fmt.Errorf("%w: %s", ErrNoSuchCredentialSlot, reference)
	}
	return SecretTarget{ServerID: serverID, Reference: reference, Token: shownPlan, Destination: PlanDestination(plan)}, nil
}

// PlanDestination is where a plan sends its credentials: the resolved program or the exact endpoint.
func PlanDestination(plan LaunchPlan) string {
	if plan.Target != nil {
		return plan.Target.URL
	}
	if plan.Program != nil {
		return plan.Program.Path
	}
	return plan.ServerID
}

// StoreSecret stores the value the user typed for target and binds it to every sink of the plan that uses it. When the
// server's plan or timeout is no longer the one the prompt was opened for, it stores nothing. The running generation is retired
// in the same transition, so nothing uses the old value afterwards.
func (h *Host) StoreSecret(ctx context.Context, target SecretTarget, value []byte) error {
	server, plan, err := h.serverAndPlan(ctx, target.ServerID)
	if err != nil {
		return err
	}
	if PlanToken(plan, server.Timeout) != target.Token {
		return ErrChangedDuringEntry
	}
	sinks := sinksUsing(plan, target.Reference)
	if len(sinks) == 0 {
		return ErrChangedDuringEntry
	}
	for _, sink := range sinks {
		if err := h.RotateCredential(plan, sink, target.Reference, value); err != nil {
			return err
		}
	}
	h.ResetFailures(target.ServerID)
	return nil
}

// UseExistingCredential lends the value already stored for reference to the plan the user was shown, as the user's
// "Use existing credential" does after an edit. When the program or endpoint changed since, it lends nothing.
func (h *Host) UseExistingCredential(ctx context.Context, serverID, shownPlan string, reference Reference) error {
	plan, err := h.planMatching(ctx, serverID, shownPlan)
	if err != nil {
		return err
	}
	sinks := sinksUsing(plan, reference)
	if len(sinks) == 0 {
		return fmt.Errorf("%w: %s", ErrNoSuchCredentialSlot, reference)
	}
	for _, sink := range sinks {
		if err := BindCredential(h.deps.Ledger, h.deps.Keychain, plan, sink, reference); err != nil {
			return err
		}
	}
	h.Retire(serverID)
	h.ResetFailures(serverID)
	return nil
}

func sinksUsing(plan LaunchPlan, reference Reference) []Sink {
	var sinks []Sink
	for _, slot := range plan.Credentials {
		for _, used := range slot.References {
			if used == reference {
				sinks = append(sinks, slot.Sink)
				break
			}
		}
	}
	return sinks
}

// Grants returns the grants recorded for a server.
func (h *Host) Grants(serverID string) []Grant {
	return h.deps.Ledger.Grants(serverID)
}

// RevokeGrant removes one grant. It applies at once: the next dispatch checks the ledger.
func (h *Host) RevokeGrant(serverID string, revoked Grant) bool {
	h.grantsMu.Lock()
	defer h.grantsMu.Unlock()
	grants := h.deps.Ledger.Grants(serverID)
	kept := grants[:0:0]
	for _, grant := range grants {
		if grant != revoked {
			kept = append(kept, grant)
		}
	}
	if len(kept) == len(grants) {
		return false
	}
	h.deps.Ledger.SetGrants(serverID, kept)
	return true
}
