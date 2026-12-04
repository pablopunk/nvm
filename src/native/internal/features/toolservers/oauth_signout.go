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

// SignOut forgets a server's sign-in: the running generation is retired, the tokens and their binding are deleted, and
// the sign-in service is then asked to revoke them. The server needs a new sign-in afterwards.
func (h *Host) SignOut(ctx context.Context, serverID string) error {
	session, _, readErr := readOAuthSession(h.deps.Keychain, serverID)
	err := h.whileRotating(serverID, func() error {
		if err := h.deps.Keychain.Delete(KeychainService, keychainAccount(serverID, oauthSessionReference)); err != nil && readErr == nil {
			return err
		}
		h.dropOAuthBindings(serverID)
		return nil
	})
	if err != nil {
		return err
	}
	h.forgetSignInState(serverID)
	_, plan, planErr := h.serverAndPlan(ctx, serverID)
	if planErr != nil || !planTakesOAuth(plan) {
		return nil
	}
	h.recordSignInNeed(plan, "", signInChallenge{}, false)
	if readErr == nil {
		revokeCtx, cancel := context.WithTimeout(ctx, signOutRevokeWait)
		defer cancel()
		revokeTokens(revokeCtx, h.signInEndpoints(plan.Target.Class), session)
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
