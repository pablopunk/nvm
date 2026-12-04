package toolservers

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// tokenRequestWait bounds a refresh made for one request.
const tokenRequestWait = 30 * time.Second

// oauthLease is the sign-in a prepared start lends: the binding's revision, the target the tokens are bound to, and the
// session as it was read (and refreshed) for the start.
type oauthLease struct {
	revision string
	target   string
	session  oauthSession
}

// leaseOAuth is the sign-in plan lends, refreshed when its access token is about to expire or the server refused it.
// A server that asked for a sign-in for this plan and has none, or whose sign-in was refused and cannot be refreshed,
// starts nothing: ErrNeedsSignIn. A server never seen asking starts without a token; its first 401 tells.
func (h *Host) leaseOAuth(ctx context.Context, plan LaunchPlan, bindings []CredentialBinding) (*oauthLease, error) {
	if !planTakesOAuth(plan) {
		return nil, nil
	}
	binding, bound := oauthBinding(bindings, plan)
	if state, _ := h.signInOverview(plan); state == SignInNeeded {
		return nil, ErrNeedsSignIn
	}
	if !bound {
		return nil, nil
	}
	session, err := h.currentOAuthSession(ctx, plan.ServerID, binding.Revision, plan.Target.URL, false)
	if err != nil {
		return nil, err
	}
	return &oauthLease{revision: binding.Revision, target: plan.Target.URL, session: session}, nil
}

// currentOAuthSession reads the server's sign-in for revision and refreshes it when its access token is about to expire,
// the server refused it, or force is set. Refreshes of one server are serialized, and one that finds the sign-in
// replaced or forgotten meanwhile writes nothing. A refusal of the refresh token means the user must sign in again.
func (h *Host) currentOAuthSession(ctx context.Context, serverID, revision, target string, cachedOnly bool) (oauthSession, error) {
	h.mu.Lock()
	state := h.signInStateLocked(serverID)
	h.mu.Unlock()
	state.refresh.Lock()
	defer state.refresh.Unlock()
	session, stored, err := readOAuthSession(h.deps.Keychain, serverID)
	if err != nil {
		return oauthSession{}, err
	}
	if stored != revision {
		return oauthSession{}, ErrCredentialChanged
	}
	if !resourceServes(session.Resource, target) {
		return oauthSession{}, fmt.Errorf("%w: the tokens were issued for another resource", ErrNeedsSignIn)
	}
	if cachedOnly || (session.freshAt(h.deps.Clock.Now()) && !h.tokenRejected(serverID, revision)) {
		return session, nil
	}
	return h.refreshOAuthSession(ctx, serverID, revision, target, session)
}

// refreshOAuthSession trades the refresh token and stores the new tokens under the same revision, so the generation and
// the grants bound to this sign-in stay as they are.
func (h *Host) refreshOAuthSession(ctx context.Context, serverID, revision, target string, session oauthSession) (oauthSession, error) {
	if session.RefreshToken == "" {
		h.recordRefusedSignIn(serverID, revision)
		return oauthSession{}, ErrNeedsSignIn
	}
	canonical, err := platform.CanonicalToolServerTarget(target)
	if err != nil {
		return oauthSession{}, err
	}
	refreshed, err := refreshTokens(ctx, h.signInEndpoints(canonical.Class), session, h.deps.Clock.Now())
	if errors.Is(err, ErrSignInRefused) {
		h.recordRefusedSignIn(serverID, revision)
		return oauthSession{}, fmt.Errorf("%w: %v", ErrNeedsSignIn, err)
	}
	if err != nil {
		return oauthSession{}, err
	}
	h.credentialMu.Lock()
	defer h.credentialMu.Unlock()
	if _, stored, err := readOAuthSession(h.deps.Keychain, serverID); err != nil || stored != revision {
		return oauthSession{}, ErrCredentialChanged
	}
	if err := writeOAuthSession(h.deps.Keychain, serverID, revision, refreshed); err != nil {
		return oauthSession{}, err
	}
	h.rememberLentSession(serverID, revision, refreshed)
	return refreshed, nil
}

// tokenRejected reports whether the server refused the access token of revision since it was last refreshed.
func (h *Host) tokenRejected(serverID, revision string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	state := h.signIns[serverID]
	return state != nil && revision != "" && state.rejected == revision
}

// rememberLentSession keeps the forms of a refreshed session's values, so output of the server is scrubbed of them as
// of the start it was prepared for, and clears a refusal of the old token.
func (h *Host) rememberLentSession(serverID, revision string, session oauthSession) {
	h.mu.Lock()
	defer h.mu.Unlock()
	state := h.signInStateLocked(serverID)
	if state.rejected == revision {
		state.rejected = ""
	}
	state.lent = append(state.lent, secretForms(session.secrets())...)
}

// recordRefusedSignIn records that the sign-in of revision can no longer be used: the server needs a new sign-in for
// the plan that sign-in was bound to.
func (h *Host) recordRefusedSignIn(serverID, revision string) {
	fingerprint := ""
	for _, binding := range h.deps.Ledger.CredentialBindings(serverID) {
		if binding.Reference == oauthSessionReference && binding.Revision == revision {
			fingerprint = binding.Fingerprint
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	state := h.signInStateLocked(serverID)
	challenge := signInChallenge{}
	if state.need != nil && state.need.fingerprint == fingerprint {
		challenge = state.need.challenge
	}
	state.need = &signInNeed{fingerprint: fingerprint, revision: revision, challenge: challenge}
	delete(h.overviews, serverID)
}

// oauthAuthorization is the Authorization header one admitted request of gen carries: the generation's sign-in, read
// now and refreshed when needed, so a long-lived session never sends an expired token. A refresh ends when the
// generation is retired. The request that closes the session takes the token as stored and never waits on a refresh.
func (h *Host) oauthAuthorization(gen *generation, closing bool) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), tokenRequestWait)
	defer cancel()
	go cancelWhenAborted(ctx, cancel, gen.aborted)
	session, err := h.currentOAuthSession(ctx, gen.serverID, gen.oauth.revision, gen.oauth.target, closing)
	if err != nil {
		return "", err
	}
	return session.authorization(), nil
}

func cancelWhenAborted(ctx context.Context, cancel context.CancelFunc, aborted <-chan struct{}) {
	select {
	case <-aborted:
		cancel()
	case <-ctx.Done():
	}
}

// recordUnauthorized is a 401 from gen's server. A server with no sign-in now needs one for this plan; a server whose
// token was refused gets one forced refresh on its next request, and a new sign-in when that fails.
func (h *Host) recordUnauthorized(gen *generation, challenge signInChallenge) {
	h.mu.Lock()
	gen.unauthorized++
	if gen.oauth != nil {
		h.signInStateLocked(gen.serverID).rejected = gen.oauth.revision
		delete(h.overviews, gen.serverID)
		h.mu.Unlock()
		return
	}
	h.mu.Unlock()
	if gen.signInPlan != nil {
		h.recordSignInNeed(*gen.signInPlan, "", challenge, false)
	}
}

// outputSecrets are base plus the forms of every token refreshed for the server under its current sign-in, so server
// output is scrubbed of a token that was refreshed after its start was prepared.
func (h *Host) outputSecrets(serverID string, base []string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.outputSecretsLocked(serverID, base)
}

func (h *Host) outputSecretsLocked(serverID string, base []string) []string {
	state := h.signIns[serverID]
	if state == nil || len(state.lent) == 0 {
		return base
	}
	return append(append([]string(nil), base...), state.lent...)
}

// secretsOf is what output of a prepared start's server is scrubbed of: what the start lends and any token refreshed
// for it since.
func (h *Host) secretsOf(prepared preparedStart) []string {
	return h.outputSecrets(prepared.server.ID, prepared.secrets)
}
