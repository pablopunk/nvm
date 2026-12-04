package toolservers

import (
	"context"
	"strings"
	"time"
)

// signOutRevokeWait bounds the revocation requests of a sign-out; the tokens are forgotten before they start.
const signOutRevokeWait = 10 * time.Second

// StoreOAuthClientID stores the client ID the user typed in the masked prompt for a server whose sign-in service does
// not register apps. It is sent only to that service; when the server changed since the prompt opened, nothing is
// stored.
func (h *Host) StoreOAuthClientID(ctx context.Context, serverID, shownPlan string, clientID []byte) error {
	plan, err := h.planMatching(ctx, serverID, shownPlan)
	if err != nil {
		return ErrChangedDuringEntry
	}
	if !planTakesOAuth(plan) {
		return ErrNoSuchCredentialSlot
	}
	h.credentialMu.Lock()
	_, err = publishCredentialItem(h.deps.Keychain, keychainAccount(serverID, oauthClientReference), []byte(strings.TrimSpace(string(clientID))))
	h.credentialMu.Unlock()
	if err != nil {
		return err
	}
	h.clearNeedsClientID(serverID)
	return nil
}

// SignOut forgets a server's sign-in. In one transition that excludes refreshes and commits, it retires the running
// generation, cancels a sign-in in progress, advances the server's credential epoch, and reads and deletes the newest
// stored session with its bindings; the sign-in service is then asked to revoke those tokens under the network policy
// stored with them, as this build allows it, so the current config does not matter. The local delete stands whatever
// the revocation answers.
func (h *Host) SignOut(ctx context.Context, serverID string) error {
	var forgotten *oauthSession
	err := h.whileRotating(serverID, true, func() error {
		h.mu.Lock()
		h.cancelAttemptLocked(h.signInStateLocked(serverID))
		h.mu.Unlock()
		h.deps.Ledger.AdvanceCredentialEpoch(serverID, "")
		if session, _, err := readOAuthSession(h.deps.Keychain, serverID); err == nil {
			forgotten = &session
		}
		if err := h.deps.Keychain.Delete(KeychainService, keychainAccount(serverID, oauthSessionReference)); err != nil && forgotten != nil {
			return err
		}
		h.dropOAuthBindings(serverID)
		return nil
	})
	if err != nil {
		return err
	}
	h.forgetSignInState(serverID)
	if _, plan, planErr := h.serverAndPlan(ctx, serverID); planErr == nil && planTakesOAuth(plan) {
		h.recordSignInNeed(plan, "", signInChallenge{}, false)
	}
	if forgotten != nil {
		revokeCtx, cancel := context.WithTimeout(ctx, signOutRevokeWait)
		defer cancel()
		revokeTokens(revokeCtx, h.signInEndpointsFor(h.buildPolicy(forgotten.Policy)), *forgotten)
	}
	return nil
}

// dropOAuthBindings removes every binding of a server's sign-in, whatever plan it was made for.
func (h *Host) dropOAuthBindings(serverID string) {
	bindings := h.deps.Ledger.CredentialBindings(serverID)
	kept := bindings[:0:0]
	for _, binding := range bindings {
		if binding.Reference != oauthSessionReference {
			kept = append(kept, binding)
		}
	}
	h.deps.Ledger.SetCredentialBindings(serverID, kept)
}
