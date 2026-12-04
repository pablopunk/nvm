package toolservers

import (
	"context"
	"sync"
	"time"
)

// signInState is the host's memory of one server's sign-in, owned under the host lock. attempt is the one sign-in in
// progress; need is what the server last said it needs; rejected and forcedAfterRejection track a refused token
// (one forced refresh, then a sign-in); backoff paces refreshes after a transient failure; lent holds every form of
// every token the server was ever lent in this run, so its output is scrubbed of all of them. refresh serializes the
// server's refreshes and sign-out.
type signInState struct {
	attempt              *signInAttempt
	attempts             uint64
	need                 *signInNeed
	rejected             string
	forcedAfterRejection string
	backoffUntil         time.Time
	backoffStep          int
	lent                 []string
	lentSeen             map[string]bool
	refresh              sync.Mutex
}

// signInAttempt is one sign-in in progress. A newer sign-in, a sign-out or a removal cancels it under the credential
// lock, and its commit, under the same lock, stores nothing once it is cancelled.
type signInAttempt struct {
	id        uint64
	cancel    context.CancelFunc
	cancelled bool
}

// signInNeed is a server, for one plan, asking for a sign-in: its 401 challenge, the revision of the sign-in it refused
// (empty when it had none), and whether its service needs a client ID first.
type signInNeed struct {
	fingerprint   string
	revision      string
	challenge     signInChallenge
	needsClientID bool
}

// maxLentForms bounds the token forms remembered per server for scrubbing; the oldest go first.
const maxLentForms = 1024

// signInStateLocked returns the server's state, creating it. The caller holds h.mu.
func (h *Host) signInStateLocked(serverID string) *signInState {
	state := h.signIns[serverID]
	if state == nil {
		state = &signInState{lentSeen: map[string]bool{}}
		h.signIns[serverID] = state
	}
	return state
}

// beginSignIn starts a new attempt and cancels the one in progress, under the credential lock that commits sign-ins,
// so a superseded attempt can never store its tokens after this one began. done forgets the attempt.
func (h *Host) beginSignIn(ctx context.Context, serverID string) (context.Context, uint64, func()) {
	ctx, cancel := context.WithCancel(ctx)
	h.credentialMu.Lock()
	h.mu.Lock()
	state := h.signInStateLocked(serverID)
	h.cancelAttemptLocked(state)
	state.attempts++
	attempt := &signInAttempt{id: state.attempts, cancel: cancel}
	state.attempt = attempt
	delete(h.overviews, serverID)
	h.mu.Unlock()
	h.credentialMu.Unlock()
	return ctx, attempt.id, func() {
		cancel()
		h.mu.Lock()
		if state := h.signIns[serverID]; state != nil && state.attempt == attempt {
			state.attempt = nil
		}
		delete(h.overviews, serverID)
		h.mu.Unlock()
	}
}

// cancelAttemptLocked cancels the attempt in progress. The caller holds h.mu, and the credential lock when the attempt
// must not commit afterwards.
func (h *Host) cancelAttemptLocked(state *signInState) {
	if state.attempt != nil {
		state.attempt.cancelled = true
		state.attempt.cancel()
	}
}

// attemptCurrent reports whether attempt id is the server's attempt in progress and was not cancelled. The commit asks
// it under the credential lock.
func (h *Host) attemptCurrent(serverID string, id uint64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	state := h.signIns[serverID]
	return state != nil && state.attempt != nil && state.attempt.id == id && !state.attempt.cancelled
}

// cancelSignIn stops the attempt in progress and forgets the server's sign-in state, as removing it does.
func (h *Host) cancelSignIn(serverID string) {
	h.credentialMu.Lock()
	h.mu.Lock()
	if state := h.signIns[serverID]; state != nil {
		h.cancelAttemptLocked(state)
	}
	h.mu.Unlock()
	h.credentialMu.Unlock()
	h.forgetSignInState(serverID)
}

// challengeFor is the 401 challenge the server gave for plan, if any.
func (h *Host) challengeFor(plan LaunchPlan) signInChallenge {
	h.mu.Lock()
	defer h.mu.Unlock()
	if state := h.signIns[plan.ServerID]; state != nil && state.need != nil && state.need.fingerprint == plan.Fingerprint() {
		return state.need.challenge
	}
	return signInChallenge{}
}

// recordSignInNeed records that the server needs a sign-in for plan. A challenge already recorded for the same plan is
// kept when the new record has none.
func (h *Host) recordSignInNeed(plan LaunchPlan, revision string, challenge signInChallenge, needsClientID bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	state := h.signInStateLocked(plan.ServerID)
	fingerprint := plan.Fingerprint()
	if state.need != nil && state.need.fingerprint == fingerprint && challenge.MetadataURL == "" && len(challenge.Scopes) == 0 {
		challenge = state.need.challenge
	}
	state.need = &signInNeed{fingerprint: fingerprint, revision: revision, challenge: challenge, needsClientID: needsClientID}
	delete(h.overviews, plan.ServerID)
}

func (h *Host) clearNeedsClientID(serverID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if state := h.signIns[serverID]; state != nil && state.need != nil {
		state.need.needsClientID = false
	}
	delete(h.overviews, serverID)
}

// forgetSignInState drops what the host remembered of an earlier sign-in after a new one or a sign-out: the need, the
// refused token and the refresh pacing. The attempt in progress and the forms of lent tokens stay: the server may still
// echo a token it was lent before.
func (h *Host) forgetSignInState(serverID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if state := h.signIns[serverID]; state != nil {
		state.need, state.rejected, state.forcedAfterRejection = nil, "", ""
		state.backoffUntil, state.backoffStep = time.Time{}, 0
	}
	delete(h.overviews, serverID)
}

// rememberLent adds the forms of a session's values to what the server's output is scrubbed of.
func (h *Host) rememberLent(serverID string, session oauthSession) {
	h.mu.Lock()
	defer h.mu.Unlock()
	state := h.signInStateLocked(serverID)
	for _, form := range secretForms(session.secrets()) {
		if !state.lentSeen[form] {
			state.lentSeen[form] = true
			state.lent = append(state.lent, form)
		}
	}
	for len(state.lent) > maxLentForms {
		delete(state.lentSeen, state.lent[0])
		state.lent = state.lent[1:]
	}
}

// whileRotating runs write, the replacement of what a server is lent, as RotateCredential does: under the host lock the
// server is marked rotating and its generation retired, so no start, request or call uses the old value. write then
// runs under the credential lock, and, with excludeRefresh, under the server's refresh lock too, so a refresh in flight
// finishes first and none starts until write is done. The mark is cleared afterwards whether write succeeded or not.
func (h *Host) whileRotating(serverID string, excludeRefresh bool, write func() error) error {
	h.mu.Lock()
	h.rotating[serverID]++
	teardown := h.retireServerLocked(serverID)
	state := h.signInStateLocked(serverID)
	h.mu.Unlock()
	teardown()
	defer func() {
		h.mu.Lock()
		h.rotating[serverID]--
		if h.rotating[serverID] == 0 {
			delete(h.rotating, serverID)
		}
		h.mu.Unlock()
	}()
	if excludeRefresh {
		state.refresh.Lock()
		defer state.refresh.Unlock()
	}
	h.credentialMu.Lock()
	defer h.credentialMu.Unlock()
	return write()
}

// SignInState is what MCP Servers shows about a server's sign-in.
type SignInState string

// Sign-in states of a server that can sign in.
const (
	SignInNone      SignInState = ""
	SignInNeeded    SignInState = "needs-sign-in"
	SignInSigningIn SignInState = "signing-in"
	SignInSignedIn  SignInState = "signed-in"
)

// signInOverview is the sign-in state of a server's plan under its current approval and config, and whether its
// service first needs a client ID from the user.
func (h *Host) signInOverview(server ServerConfig, plan LaunchPlan) (SignInState, bool) {
	if !planTakesOAuth(plan) {
		return SignInNone, false
	}
	bindings := h.deps.Ledger.CredentialBindings(plan.ServerID)
	config := oauthConfigKey(h.deps.Ledger, plan, server.Timeout)
	binding, bound := oauthBinding(bindings, plan, config)
	h.mu.Lock()
	defer h.mu.Unlock()
	state := h.signIns[plan.ServerID]
	if state != nil && state.attempt != nil {
		return SignInSigningIn, false
	}
	need := state != nil && state.need != nil && state.need.fingerprint == plan.Fingerprint() && (!bound || state.need.revision == binding.Revision)
	switch {
	case need:
		return SignInNeeded, state.need.needsClientID
	case bound:
		return SignInSignedIn, false
	case hasStaleOAuthBinding(bindings, plan, config):
		return SignInNeeded, false
	}
	return SignInNone, false
}
