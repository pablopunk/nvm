package toolservers

import (
	"context"
	"sync"
)

// signInState is the host's memory of one server's sign-in, owned under the host lock: the attempt in progress, what
// the server last said it needs, a token it refused, and the forms of tokens refreshed under the current revision, so
// output is scrubbed of them too.
type signInState struct {
	attempt  *signInAttempt
	need     *signInNeed
	rejected string
	lent     []string
	refresh  sync.Mutex
}

type signInAttempt struct {
	cancel context.CancelFunc
}

// signInNeed is a server, for one plan, asking for a sign-in: its 401 challenge, the revision of the sign-in it refused
// (empty when it had none), and whether its service needs a client ID first.
type signInNeed struct {
	fingerprint   string
	revision      string
	challenge     signInChallenge
	needsClientID bool
}

// signInStateLocked returns the server's state, creating it. The caller holds h.mu.
func (h *Host) signInStateLocked(serverID string) *signInState {
	state := h.signIns[serverID]
	if state == nil {
		state = &signInState{}
		h.signIns[serverID] = state
	}
	return state
}

// beginSignIn records an attempt in progress and cancels an earlier one of the same server, so the latest choice of the
// user wins. done forgets it.
func (h *Host) beginSignIn(ctx context.Context, serverID string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	attempt := &signInAttempt{cancel: cancel}
	h.mu.Lock()
	state := h.signInStateLocked(serverID)
	if state.attempt != nil {
		state.attempt.cancel()
	}
	state.attempt = attempt
	delete(h.overviews, serverID)
	h.mu.Unlock()
	return ctx, func() {
		cancel()
		h.mu.Lock()
		if state := h.signIns[serverID]; state != nil && state.attempt == attempt {
			state.attempt = nil
		}
		delete(h.overviews, serverID)
		h.mu.Unlock()
	}
}

// cancelSignIn stops an attempt in progress and forgets the server's sign-in state, as removing it does.
func (h *Host) cancelSignIn(serverID string) {
	h.mu.Lock()
	if state := h.signIns[serverID]; state != nil && state.attempt != nil {
		state.attempt.cancel()
	}
	h.mu.Unlock()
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

// forgetSignInState drops what the host remembered of an earlier sign-in after a new one or a sign-out. An attempt in
// progress is kept.
func (h *Host) forgetSignInState(serverID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if state := h.signIns[serverID]; state != nil {
		state.need, state.rejected, state.lent = nil, "", nil
	}
	delete(h.overviews, serverID)
}

// whileRotating runs write, the replacement of what a server is lent, as RotateCredential does: under the host lock the
// server is marked rotating and its generation retired, so no start, request or call uses the old value; write then
// runs under the credential lock, and the mark is cleared afterwards whether it succeeded or not.
func (h *Host) whileRotating(serverID string, write func() error) error {
	h.mu.Lock()
	h.rotating[serverID]++
	teardown := h.retireServerLocked(serverID)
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

// signInOverview is the sign-in state of a plan, and whether its service first needs a client ID from the user.
func (h *Host) signInOverview(plan LaunchPlan) (SignInState, bool) {
	if !planTakesOAuth(plan) {
		return SignInNone, false
	}
	bindings := h.deps.Ledger.CredentialBindings(plan.ServerID)
	binding, bound := oauthBinding(bindings, plan)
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
	case hasStaleOAuthBinding(bindings, plan):
		return SignInNeeded, false
	}
	return SignInNone, false
}
