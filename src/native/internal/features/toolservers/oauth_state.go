package toolservers

import (
	"context"
	"sync"
	"time"
)

// signInState is the host's memory of one server's sign-in, owned under the host lock. attempt is the one sign-in in
// progress; need is what the server last said it needs. rejectedBearer and forcedBearer are keyed by access token
// (bearerKey), never by sign-in: the token the server refused, and the token a forced refresh produced, so a refusal of
// that new token needs a sign-in while a refusal of an older one is ignored. backoff paces refreshes after a transient
// failure. lent holds every form of every token the server was lent, each until its token has expired, so the server's
// output is scrubbed of all of them. refresh serializes the server's refreshes with each other and with sign-out.
type signInState struct {
	attempt        *signInAttempt
	attempts       uint64
	need           *signInNeed
	rejectedBearer string
	forcedBearer   string
	backoffUntil   time.Time
	backoffStep    int
	lent           map[string]time.Time
	refresh        sync.Mutex
}

// signInAttempt is one sign-in in progress. A newer sign-in, a sign-out or a removal cancels it under the credential
// lock, and its commit, under the same lock, stores nothing once it is cancelled.
type signInAttempt struct {
	id          uint64
	epoch       uint64
	plan        LaunchPlan
	fingerprint string
	ctx         context.Context
	cancel      context.CancelFunc
	cancelled   bool
}

// signInNeed is a server, for one plan, asking for a sign-in: its 401 challenge, the revision of the sign-in it refused
// (empty when it had none), and whether its service needs a client ID first.
type signInNeed struct {
	fingerprint   string
	revision      string
	challenge     signInChallenge
	needsClientID bool
}

// lentAfterExpiry is how long a token's forms are still scrubbed after the token expired; a token without an expiry,
// and a refresh token, are scrubbed for the life of the process.
const lentAfterExpiry = 24 * time.Hour

// signInStateLocked returns the server's state, creating it. The caller holds h.mu.
func (h *Host) signInStateLocked(serverID string) *signInState {
	state := h.signIns[serverID]
	if state == nil {
		state = &signInState{lent: map[string]time.Time{}}
		h.signIns[serverID] = state
	}
	return state
}

// beginSignIn validates the shown plan and starts a new attempt for it, in one step under the credential lock that
// commits sign-ins and moves epochs: the entry is read afresh, the plan, its approval, its fingerprint and the
// server's credential epoch are captured together, and the attempt in progress is cancelled, so a superseded attempt
// can never store its tokens after this one began. done forgets the attempt.
func (h *Host) beginSignIn(ctx context.Context, serverID, shownPlan string) (context.Context, *signInAttempt, func(), error) {
	h.credentialMu.Lock()
	defer h.credentialMu.Unlock()
	h.syncCredentialEpochsLocked()
	_, plan, err := h.signInPlan(ctx, serverID, shownPlan)
	if err != nil {
		return nil, nil, nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	attempt := &signInAttempt{
		epoch: h.credentialEpochOf(serverID), plan: plan, fingerprint: plan.Fingerprint(), ctx: ctx, cancel: cancel,
	}
	h.mu.Lock()
	state := h.signInStateLocked(serverID)
	h.cancelAttemptLocked(state)
	state.attempts++
	attempt.id = state.attempts
	state.attempt = attempt
	delete(h.overviews, serverID)
	h.mu.Unlock()
	return ctx, attempt, func() {
		cancel()
		h.mu.Lock()
		if state := h.signIns[serverID]; state != nil && state.attempt == attempt {
			state.attempt = nil
		}
		delete(h.overviews, serverID)
		h.mu.Unlock()
	}, nil
}

// cancelAttemptLocked cancels the attempt in progress. The caller holds h.mu, and the credential lock when the attempt
// must not commit afterwards.
func (h *Host) cancelAttemptLocked(state *signInState) {
	if state.attempt != nil {
		state.attempt.cancelled = true
		state.attempt.cancel()
	}
}

// attemptMayCommit reports whether attempt is still the server's attempt in progress, was not cancelled and its
// context has not ended. The commit asks it under the credential lock.
func (h *Host) attemptMayCommit(serverID string, attempt *signInAttempt) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	state := h.signIns[serverID]
	return state != nil && state.attempt == attempt && !attempt.cancelled && attempt.ctx.Err() == nil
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
// refused and forced bearers and the refresh pacing. The attempt in progress and the forms of lent tokens stay: the
// server may still echo a token it was lent before.
func (h *Host) forgetSignInState(serverID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if state := h.signIns[serverID]; state != nil {
		state.need, state.rejectedBearer, state.forcedBearer = nil, "", ""
		state.backoffUntil, state.backoffStep = time.Time{}, 0
	}
	delete(h.overviews, serverID)
}

// rememberLent adds the forms of a session's values to what the server's output is scrubbed of: the access token until
// a day after it expires (for the life of the process when it has none), the refresh token and client secret for the
// life of the process. Tokens that have expired are dropped then; no token still valid is ever dropped.
func (h *Host) rememberLent(serverID string, session oauthSession) {
	h.mu.Lock()
	defer h.mu.Unlock()
	state := h.signInStateLocked(serverID)
	now := h.deps.Clock.Now()
	for form, until := range state.lent {
		if !until.IsZero() && now.After(until) {
			delete(state.lent, form)
		}
	}
	accessUntil := time.Time{}
	if !session.Expiry.IsZero() {
		accessUntil = session.Expiry.Add(lentAfterExpiry)
	}
	keep := func(value string, until time.Time) {
		for _, form := range secretForms([]string{value}) {
			if current, seen := state.lent[form]; !seen || (!current.IsZero() && (until.IsZero() || until.After(current))) {
				state.lent[form] = until
			}
		}
	}
	keep(session.AccessToken, accessUntil)
	for _, value := range []string{session.RefreshToken, session.ClientSecret} {
		if value != "" {
			keep(value, time.Time{})
		}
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

// signInOverview is the sign-in state of a server's plan in its current credential epoch, and whether its service
// first needs a client ID from the user.
func (h *Host) signInOverview(server ServerConfig, plan LaunchPlan) (SignInState, bool) {
	if !planTakesOAuth(plan) {
		return SignInNone, false
	}
	epoch := h.credentialEpochOf(plan.ServerID)
	bindings := h.deps.Ledger.CredentialBindings(plan.ServerID)
	binding, bound := oauthBinding(bindings, plan, epoch)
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
	case hasStaleOAuthBinding(bindings, plan, epoch):
		return SignInNeeded, false
	}
	return SignInNone, false
}

// hasStoredSignIn reports whether the keychain holds tokens of a sign-in of the server, valid or not: Sign Out is
// offered while it does.
func (h *Host) hasStoredSignIn(serverID string) bool {
	_, err := h.deps.Keychain.Get(KeychainService, keychainAccount(serverID, oauthSessionReference))
	return err == nil
}
