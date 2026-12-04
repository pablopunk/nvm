package toolservers

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// tokenRequestWait bounds a refresh made for one request.
const tokenRequestWait = 30 * time.Second

// refreshBackoff is how long refreshes pause after each transient failure of the sign-in service in a row.
var refreshBackoff = []time.Duration{time.Second, 4 * time.Second, 16 * time.Second, time.Minute}

// oauthLease is the sign-in a prepared start lends: the binding's revision, the target the tokens are bound to, and the
// session as it was read (and refreshed) for the start.
type oauthLease struct {
	revision string
	target   string
	session  oauthSession
}

// leaseOAuth is the sign-in the server's plan lends under its current approval and config, refreshed when due. A
// server that asked for a sign-in for this plan and has none, or whose sign-in is stale or was refused, starts
// nothing: ErrNeedsSignIn. A server never seen asking starts without a token; its first 401 tells.
func (h *Host) leaseOAuth(ctx context.Context, server ServerConfig, plan LaunchPlan, bindings []CredentialBinding) (*oauthLease, error) {
	if !planTakesOAuth(plan) {
		return nil, nil
	}
	if state, _ := h.signInOverview(server, plan); state == SignInNeeded {
		return nil, ErrNeedsSignIn
	}
	binding, bound := oauthBinding(bindings, plan, oauthConfigKey(h.deps.Ledger, plan, server.Timeout))
	if !bound {
		return nil, nil
	}
	session, err := h.currentOAuthSession(ctx, plan.ServerID, binding.Revision, plan.Target.URL, false)
	if err != nil {
		return nil, err
	}
	return &oauthLease{revision: binding.Revision, target: plan.Target.URL, session: session}, nil
}

// currentOAuthSession reads the server's sign-in of revision for target, refreshing it when it is due or the server
// refused it. Refreshes of one server are serialized with each other and with sign-out. closing reads the stored
// session without waiting on a refresh, for the request that ends a session. Every session read is remembered for
// scrubbing.
func (h *Host) currentOAuthSession(ctx context.Context, serverID, revision, target string, closing bool) (oauthSession, error) {
	if closing {
		return h.storedSessionFor(serverID, revision, target)
	}
	h.mu.Lock()
	state := h.signInStateLocked(serverID)
	h.mu.Unlock()
	state.refresh.Lock()
	defer state.refresh.Unlock()
	session, err := h.storedSessionFor(serverID, revision, target)
	if err != nil {
		return oauthSession{}, err
	}
	now := h.deps.Clock.Now()
	forced := h.tokenRejected(serverID, revision)
	if !forced && session.usableAt(now) && !session.dueForRefreshAt(now) {
		return session, nil
	}
	if session.RefreshToken == "" {
		if !forced && session.usableAt(now) {
			return session, nil
		}
		h.recordRefusedSignIn(serverID, revision)
		return oauthSession{}, ErrNeedsSignIn
	}
	if h.refreshPaused(serverID, now) {
		return keepOrUnavailable(session, now, forced)
	}
	return h.refreshOAuthSession(ctx, serverID, revision, session, forced)
}

// storedSessionFor is the stored session if it is still revision's and was issued for target.
func (h *Host) storedSessionFor(serverID, revision, target string) (oauthSession, error) {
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
	h.rememberLent(serverID, session)
	return session, nil
}

// keepOrUnavailable lends a session whose refresh cannot run now while its token is still valid; otherwise the
// failure is transient and the session is kept for a later refresh.
func keepOrUnavailable(session oauthSession, now time.Time, forced bool) (oauthSession, error) {
	if !forced && session.usableAt(now) {
		return session, nil
	}
	return oauthSession{}, ErrSignInServiceUnavailable
}

// refreshOAuthSession trades the refresh token and stores the new tokens under the same revision, so the generation and
// the grants bound to this sign-in stay. Only a terminal refusal (such as invalid_grant) makes the server need a new
// sign-in; a busy, failing or unreachable service keeps the session and pauses refreshes.
func (h *Host) refreshOAuthSession(ctx context.Context, serverID, revision string, session oauthSession, forced bool) (oauthSession, error) {
	refreshed, err := refreshTokens(ctx, h.signInEndpointsFor(session.Policy), session, h.deps.Clock.Now())
	if errors.Is(err, ErrSignInRefused) {
		h.recordRefusedSignIn(serverID, revision)
		return oauthSession{}, ErrNeedsSignIn
	}
	if err != nil {
		h.pauseRefreshes(serverID, h.deps.Clock.Now())
		return keepOrUnavailable(session, h.deps.Clock.Now(), forced)
	}
	h.credentialMu.Lock()
	defer h.credentialMu.Unlock()
	if _, stored, err := readOAuthSession(h.deps.Keychain, serverID); err != nil || stored != revision {
		return oauthSession{}, ErrCredentialChanged
	}
	if err := writeOAuthSession(h.deps.Keychain, serverID, revision, refreshed); err != nil {
		return oauthSession{}, err
	}
	h.rememberLent(serverID, refreshed)
	h.refreshSucceeded(serverID, revision, forced)
	return refreshed, nil
}

// refreshPaused reports whether refreshes of the server wait out a backoff at now.
func (h *Host) refreshPaused(serverID string, now time.Time) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	state := h.signIns[serverID]
	return state != nil && now.Before(state.backoffUntil)
}

func (h *Host) pauseRefreshes(serverID string, now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	state := h.signInStateLocked(serverID)
	state.backoffUntil = now.Add(refreshBackoff[min(state.backoffStep, len(refreshBackoff)-1)])
	state.backoffStep++
}

// refreshSucceeded clears the backoff; a forced refresh also clears the refusal and is remembered, so a server that
// refuses the new token too needs a sign-in instead of another refresh.
func (h *Host) refreshSucceeded(serverID, revision string, forced bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	state := h.signInStateLocked(serverID)
	state.backoffUntil, state.backoffStep = time.Time{}, 0
	if forced {
		state.rejected, state.forcedAfterRejection = "", revision
	}
}

// tokenRejected reports whether the server refused the access token of revision since it was last refreshed.
func (h *Host) tokenRejected(serverID, revision string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	state := h.signIns[serverID]
	return state != nil && revision != "" && state.rejected == revision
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
	state.rejected = ""
	delete(h.overviews, serverID)
}

// oauthAuthorization is the Authorization header one admitted request of gen carries: the generation's sign-in, read
// now and refreshed when due, so a long-lived session never sends an expired token. A refresh ends when the generation
// is retired. The request that closes the session takes the token as stored and never waits on a refresh.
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

// recordUnauthorized is a 401 from gen's server. A server with no sign-in now needs one for this plan. A refused token
// gets one forced refresh on the next request; a server that refuses the token of that refresh too needs a sign-in.
func (h *Host) recordUnauthorized(gen *generation, challenge signInChallenge) {
	h.mu.Lock()
	gen.unauthorized++
	if gen.oauth == nil {
		h.mu.Unlock()
		if gen.signInPlan != nil {
			h.recordSignInNeed(*gen.signInPlan, "", challenge, false)
		}
		return
	}
	state := h.signInStateLocked(gen.serverID)
	refreshedAlready := state.forcedAfterRejection == gen.oauth.revision
	if !refreshedAlready {
		state.rejected = gen.oauth.revision
	}
	delete(h.overviews, gen.serverID)
	h.mu.Unlock()
	if refreshedAlready {
		h.recordRefusedSignIn(gen.serverID, gen.oauth.revision)
	}
}

// outputSecrets are base plus every form of every token the server was lent in this run, so its output is scrubbed of
// a token lent before the current one too.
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

// secretsOf is what output of a prepared start's server is scrubbed of: what the start lends and every token the
// server was lent in this run.
func (h *Host) secretsOf(prepared preparedStart) []string {
	return h.outputSecrets(prepared.server.ID, prepared.secrets)
}
