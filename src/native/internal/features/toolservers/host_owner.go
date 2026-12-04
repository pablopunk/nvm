package toolservers

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// installGeneration is a state transition of the host, as is every function of this file: each runs under h.mu, and
// each teardown it returns runs after the lock is released. It reuses the server's starting or ready generation of the same identity, or retires the current
// one and installs a new generation for the prepared start. It refuses when the host is shutting down, when the
// server was retired since the start was prepared, and while the restart backoff of this identity runs.
func (h *Host) installGeneration(ctx context.Context, prepared preparedStart) (gen *generation, created bool, teardown func(), err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	teardown = func() {}
	serverID := prepared.server.ID
	if h.shuttingDown || h.epochs[serverID] != prepared.epoch {
		return nil, false, teardown, ErrRetired
	}
	if h.rotating[serverID] > 0 {
		return nil, false, teardown, ErrCredentialRotating
	}
	existing := h.generations[serverID]
	if existing != nil && existing.key == prepared.key() && (existing.state == generationStarting || existing.state == generationReady) {
		return existing, false, teardown, nil
	}
	if err := h.restartRecordLocked(serverID, prepared.key()).blocked(h.deps.Clock.Now()); err != nil {
		return nil, false, teardown, err
	}
	if existing != nil {
		teardown = h.retireGenerationLocked(existing)
	}
	gen = newGeneration(h, prepared)
	startCtx, cancel := context.WithCancel(ctx)
	gen.startCtx, gen.cancelStartup = startCtx, cancel
	h.generations[serverID] = gen
	return gen, true, teardown, nil
}

// recordStartup records the startup outcome. A generation retired or replaced meanwhile closes what it connected and
// reports ErrRetired; a failure of the current generation counts toward its identity's backoff and removes it.
func (h *Host) recordStartup(gen *generation, session toolSession, tools []ToolDefinition, err error) {
	h.mu.Lock()
	cancel := gen.cancelStartup
	gen.cancelStartup = nil
	current := h.generations[gen.serverID] == gen && gen.state == generationStarting
	switch {
	case !current:
		gen.state, gen.startErr = generationRetired, ErrRetired
	case err != nil:
		scrubbed := scrubError(err, h.outputSecretsLocked(gen.serverID, gen.secrets))
		if gen.unauthorized > 0 {
			scrubbed = ErrNeedsSignIn
		}
		gen.state, gen.startErr = generationFailed, scrubbed
		delete(h.generations, gen.serverID)
		h.restartRecordLocked(gen.serverID, gen.key).recordFailure(h.deps.Clock.Now())
		h.failures[gen.serverID] = startupFailureText(scrubbed)
	default:
		gen.state, gen.session, gen.tools = generationReady, session, tools
		gen.lastActive = h.deps.Clock.Now()
		h.known[gen.serverID] = knownTools{launch: gen.launch, key: gen.key, tools: append([]ToolDefinition(nil), tools...)}
		delete(h.failures, gen.serverID)
	}
	tracked := gen.startupTracked
	close(gen.ready)
	h.mu.Unlock()
	cancel()
	if !current && session != nil {
		session.close()
		waitForSessionEnd(session)
	}
	if tracked {
		h.teardowns.end()
	}
}

// recordSessionEnd records that a ready generation's connection is gone: it counts as a failure of its identity and
// the generation is removed, so the next start begins a new one.
func (h *Host) recordSessionEnd(gen *generation) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if gen.state != generationReady {
		return
	}
	gen.state = generationEnded
	if h.generations[gen.serverID] == gen {
		delete(h.generations, gen.serverID)
		h.restartRecordLocked(gen.serverID, gen.key).recordFailure(h.deps.Clock.Now())
	}
}

// admitLaunch admits the creation of a generation's process and keeps every transition waiting until it exists.
func (h *Host) admitLaunch(gen *generation) (func(), error) {
	h.mu.Lock()
	if err := h.admissionLocked(gen, generationStarting); err != nil {
		h.mu.Unlock()
		return nil, err
	}
	return h.mu.Unlock, nil
}

// admitRequest admits one HTTP request of a generation. The DELETE that ends its own session is always sent, under
// its own bounded context. Every other request ends when the generation is retired or the host shuts down, and a
// request of a starting generation also ends if the startup is cancelled before its headers arrive, such as the
// standalone stream the SDK opens on a detached context.
func (h *Host) admitRequest(gen *generation, method string) (platform.RequestScope, error) {
	scope, err := h.admitRequestState(gen, method)
	if err != nil || gen.oauth == nil {
		return scope, err
	}
	authorization, err := h.oauthAuthorization(gen, method == sessionCloseMethod)
	if err != nil {
		return platform.RequestScope{}, err
	}
	scope.Headers = map[string]string{oauthSink.Name: authorization}
	return scope, nil
}

// admitRequestState is the admission of one request against the live state, under the host lock.
func (h *Host) admitRequestState(gen *generation, method string) (platform.RequestScope, error) {
	if method == sessionCloseMethod {
		return platform.RequestScope{}, nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	want := generationStarting
	if gen.state == generationReady {
		want = generationReady
	}
	if err := h.admissionLocked(gen, want); err != nil {
		return platform.RequestScope{}, err
	}
	scope := platform.RequestScope{Abort: gen.aborted}
	if want == generationStarting {
		scope.UntilHeaders = gen.startCtx.Done()
	}
	return scope, nil
}

// admissionLocked checks the live state: the host is not shutting down, the generation is the server's current one
// in the expected state, and the approval and credential revisions are those the generation was prepared with.
func (h *Host) admissionLocked(gen *generation, want generationState) error {
	if h.shuttingDown || h.generations[gen.serverID] != gen || gen.state != want {
		return ErrRetired
	}
	return h.liveIdentityLocked(gen.serverID, gen.launch, gen.bindings)
}

func (h *Host) liveIdentityLocked(serverID, launch, bindings string) error {
	approval, ok := h.deps.Ledger.LaunchApproval(serverID)
	if !ok || approval.Fingerprint != launch {
		return ErrChangedSinceApproval
	}
	if bindingsFingerprint(h.deps.Ledger.CredentialBindings(serverID), launch) != bindings {
		return ErrCredentialChanged
	}
	return nil
}

// registerCall admits one call of a ready, current generation and records how to cancel it.
func (h *Host) registerCall(gen *generation, cancel context.CancelFunc) (int, toolSession, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.admissionLocked(gen, generationReady); err != nil {
		return 0, nil, err
	}
	gen.nextCall++
	gen.inflight[gen.nextCall] = cancel
	return gen.nextCall, gen.session, nil
}

// unauthorizedCount is how many 401s gen's server answered so far.
func (h *Host) unauthorizedCount(gen *generation) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return gen.unauthorized
}

// unregisterCall forgets a finished call and reports whether its generation was retired meanwhile, so its late
// result is dropped.
func (h *Host) unregisterCall(gen *generation, id int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(gen.inflight, id)
	return gen.state == generationRetired
}

// restartRecordLocked is the failure record of one server under one generation identity: an edit, a rebinding or a
// rotation starts a fresh record, while repeated failures of the same identity back off.
func (h *Host) restartRecordLocked(serverID, key string) *restartRecord {
	id := serverID + "\x00" + key
	record := h.restarts[id]
	if record == nil {
		record = &restartRecord{}
		h.restarts[id] = record
	}
	return record
}
