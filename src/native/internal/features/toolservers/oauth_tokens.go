package toolservers

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// tokenRequestWait bounds a refresh made for one request.
const tokenRequestWait = 30 * time.Second

// refreshBackoff is how long refreshes pause after each transient failure of the sign-in service in a row.
var refreshBackoff = []time.Duration{time.Second, 4 * time.Second, 16 * time.Second, time.Minute}

// oauthLease is the sign-in a prepared start lends: the binding's revision and epoch, the target the tokens are bound
// to, and the session as it was read (and refreshed) for the start. A request of the generation is admitted only while
// the server's credential epoch is still the lease's.
type oauthLease struct {
	revision string
	epoch    uint64
	target   string
	session  oauthSession
}

// leaseOAuth is the sign-in the server's plan lends in its current credential epoch, refreshed when due. A server that
// asked for a sign-in for this plan and has none, or whose sign-in is stale or was refused, starts nothing:
// ErrNeedsSignIn. A server never seen asking starts without a token; its first 401 tells.
func (h *Host) leaseOAuth(ctx context.Context, server ServerConfig, plan LaunchPlan, bindings []CredentialBinding) (*oauthLease, error) {
	if !planTakesOAuth(plan) {
		return nil, nil
	}
	h.syncCredentialEpochs()
	if state, _ := h.signInOverview(server, plan); state == SignInNeeded {
		return nil, ErrNeedsSignIn
	}
	epoch := h.credentialEpochOf(server.ID)
	binding, bound := oauthBinding(bindings, plan, epoch)
	if !bound {
		return nil, nil
	}
	lease := &oauthLease{revision: binding.Revision, epoch: epoch, target: plan.Target.URL}
	session, err := h.currentOAuthSession(ctx, plan.ServerID, *lease, false)
	if err != nil {
		return nil, err
	}
	lease.session = session
	return lease, nil
}

// currentOAuthSession reads the server's sign-in of the lease, refreshing it when it is due or the server refused its
// token. Refreshes of one server are serialized with each other and with sign-out. closing reads the stored session
// without waiting on a refresh, for the request that ends a session. Every session read is remembered for scrubbing.
func (h *Host) currentOAuthSession(ctx context.Context, serverID string, lease oauthLease, closing bool) (oauthSession, error) {
	if closing {
		return h.storedSessionFor(serverID, lease)
	}
	h.mu.Lock()
	state := h.signInStateLocked(serverID)
	h.mu.Unlock()
	state.refresh.Lock()
	defer state.refresh.Unlock()
	session, err := h.storedSessionFor(serverID, lease)
	if err != nil {
		return oauthSession{}, err
	}
	now := h.deps.Clock.Now()
	forced := h.bearerRejected(serverID, session.AccessToken)
	if !forced && session.usableAt(now) && !session.dueForRefreshAt(now) {
		return session, nil
	}
	if session.RefreshToken == "" {
		if !forced && session.usableAt(now) {
			return session, nil
		}
		h.recordRefusedSignIn(serverID, lease.revision)
		return oauthSession{}, ErrNeedsSignIn
	}
	if h.refreshPaused(serverID, now) {
		return keepOrUnavailable(session, now, forced)
	}
	return h.refreshOAuthSession(ctx, serverID, lease, session, forced)
}

// storedSessionFor is the stored session if it is still the lease's sign-in, in the server's current credential
// epoch, issued for the lease's target.
func (h *Host) storedSessionFor(serverID string, lease oauthLease) (oauthSession, error) {
	session, stored, err := readOAuthSession(h.deps.Keychain, serverID)
	if err != nil {
		return oauthSession{}, err
	}
	if stored != lease.revision {
		return oauthSession{}, ErrCredentialChanged
	}
	if current := h.deps.Ledger.CredentialEpoch(serverID).Epoch; session.Epoch != lease.epoch || current != lease.epoch {
		return oauthSession{}, fmt.Errorf("%w: the server changed since it was signed in", ErrNeedsSignIn)
	}
	if !resourceServes(session.Resource, lease.target) {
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

// buildPolicy is a stored network policy as this build allows it: plain loopback http only where the build itself has
// that capability, whatever a stored session says.
func (h *Host) buildPolicy(stored platform.SignInPolicy) platform.SignInPolicy {
	stored.PlaintextLoopback = stored.PlaintextLoopback && h.deps.PlaintextLoopbackSignIn
	return stored
}

// refreshOAuthSession trades the refresh token and stores the new tokens under the same revision, so the generation and
// the grants bound to this sign-in stay. Only a terminal refusal (such as invalid_grant) makes the server need a new
// sign-in; a busy, failing or unreachable service keeps the session and pauses refreshes. Tokens the service returned
// that cannot be stored, because the sign-in was replaced or forgotten meanwhile, are revoked at once.
func (h *Host) refreshOAuthSession(ctx context.Context, serverID string, lease oauthLease, session oauthSession, forced bool) (oauthSession, error) {
	endpoints := h.signInEndpointsFor(h.buildPolicy(session.Policy))
	refreshed, err := refreshTokens(ctx, endpoints, session, h.deps.Clock.Now())
	if errors.Is(err, ErrSignInRefused) {
		h.recordRefusedSignIn(serverID, lease.revision)
		return oauthSession{}, ErrNeedsSignIn
	}
	if err != nil {
		h.pauseRefreshes(serverID, h.deps.Clock.Now())
		return keepOrUnavailable(session, h.deps.Clock.Now(), forced)
	}
	h.rememberLent(serverID, refreshed)
	h.credentialMu.Lock()
	defer h.credentialMu.Unlock()
	if _, err := h.storedSessionFor(serverID, lease); err != nil {
		revokeUnstoredTokens(endpoints, refreshed)
		return oauthSession{}, ErrCredentialChanged
	}
	if err := writeOAuthSession(h.deps.Keychain, serverID, lease.revision, refreshed); err != nil {
		return oauthSession{}, err
	}
	h.refreshSucceeded(serverID, refreshed.AccessToken, forced)
	return refreshed, nil
}

// revokeUnstoredTokens asks the service to revoke tokens a refresh got for a sign-in that is gone, off the caller.
func revokeUnstoredTokens(endpoints signInEndpoints, session oauthSession) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), signOutRevokeWait)
		defer cancel()
		revokeTokens(ctx, endpoints, session)
	}()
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

// refreshSucceeded clears the backoff and the refusal. A forced refresh remembers the bearer it produced, so a server
// that refuses that new token too needs a sign-in; a scheduled refresh clears that memory.
func (h *Host) refreshSucceeded(serverID, accessToken string, forced bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	state := h.signInStateLocked(serverID)
	state.backoffUntil, state.backoffStep = time.Time{}, 0
	state.rejectedBearer, state.forcedBearer = "", ""
	if forced {
		state.forcedBearer = bearerKey(accessToken)
	}
}

// bearerRejected reports whether the server refused this access token.
func (h *Host) bearerRejected(serverID, accessToken string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	state := h.signIns[serverID]
	return state != nil && state.rejectedBearer != "" && state.rejectedBearer == bearerKey(accessToken)
}

// bearerAccepted is a success of a request that carried authorization: the token works, so a forced refresh's marker
// for it is cleared.
func (h *Host) bearerAccepted(serverID, authorization string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if state := h.signIns[serverID]; state != nil && state.forcedBearer == bearerKey(authorization) {
		state.forcedBearer = ""
	}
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
	state.rejectedBearer, state.forcedBearer = "", ""
	delete(h.overviews, serverID)
}

// oauthAuthorization is the Authorization header one admitted request of gen carries: the generation's sign-in, read
// now and refreshed when due, so a long-lived session never sends an expired token, and refused once the server's
// credential epoch moved on. A refresh ends when the generation is retired. The request that closes the session takes
// the token as stored and never waits on a refresh.
func (h *Host) oauthAuthorization(gen *generation, closing bool) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), tokenRequestWait)
	defer cancel()
	go cancelWhenAborted(ctx, cancel, gen.aborted)
	session, err := h.currentOAuthSession(ctx, gen.serverID, *gen.oauth, closing)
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

// recordUnauthorized is a 401 from gen's server for the bearer authorization carried. A server with no sign-in now
// needs one for this plan. Otherwise it is one compare-and-set under the credential lock, which every write of a
// bearer also takes: when authorization is not the stored bearer of the generation's sign-in, nothing changes, not
// even the generation's count of refusals; the current bearer gets one forced refresh on the next request, and a
// refusal of the bearer that forced refresh produced needs a sign-in.
func (h *Host) recordUnauthorized(gen *generation, challenge signInChallenge, authorization string) {
	if gen.oauth == nil {
		h.mu.Lock()
		gen.unauthorized++
		h.mu.Unlock()
		if gen.signInPlan != nil {
			h.recordSignInNeed(*gen.signInPlan, "", challenge, false)
		}
		return
	}
	if h.beforeRefusalCheck != nil {
		h.beforeRefusalCheck()
	}
	h.credentialMu.Lock()
	defer h.credentialMu.Unlock()
	stored, revision, err := readOAuthSession(h.deps.Keychain, gen.serverID)
	if err != nil || revision != gen.oauth.revision || bearerKey(stored.authorization()) != bearerKey(authorization) {
		return
	}
	h.mu.Lock()
	gen.unauthorized++
	state := h.signInStateLocked(gen.serverID)
	refreshedAlready := state.forcedBearer == bearerKey(authorization)
	if !refreshedAlready {
		state.rejectedBearer = bearerKey(authorization)
	}
	delete(h.overviews, gen.serverID)
	h.mu.Unlock()
	if refreshedAlready {
		h.recordRefusedSignIn(gen.serverID, gen.oauth.revision)
	}
}

// outputSecrets are base plus every form of every token the server was lent and that has not long expired, longest
// first, so its output is scrubbed of a token lent before the current one too.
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
	forms := append([]string(nil), base...)
	for form := range state.lent {
		forms = append(forms, form)
	}
	sort.SliceStable(forms, func(i, j int) bool { return len(forms[i]) > len(forms[j]) })
	return forms
}

// secretsOf is what output of a prepared start's server is scrubbed of: what the start lends and every token the
// server was lent.
func (h *Host) secretsOf(prepared preparedStart) []string {
	return h.outputSecrets(prepared.server.ID, prepared.secrets)
}
