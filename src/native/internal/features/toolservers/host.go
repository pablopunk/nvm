package toolservers

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// HostDeps are the ports and stores a Host uses.
type HostDeps struct {
	File     *ConfigFile
	Programs platform.LocalPrograms
	HTTP     platform.ToolServerHTTP
	Keychain platform.Keychain
	Ledger   Ledger
	Asker    Asker
	Clock    platform.Clock
	// Browser shows a sign-in's authorization page; only SignIn uses it.
	Browser platform.SignInBrowser
	// PlaintextLoopbackSignIn lets sign-in endpoints on this computer use plain http: a capability of tests and
	// automation builds only.
	PlaintextLoopbackSignIn bool
}

// Host owns the running servers and is their one state owner: generations, their startup outcomes, admission of
// every process creation and credential-bearing request, credential rotation, retirement, restart records and import
// saves all change under its single lock. Start is the only authorized startup path: discovery, Test, restarts and
// every call go through it, and it starts nothing and lends nothing unless the current config's plan matches the
// approved launch fingerprint and every credential it would lend is bound to that fingerprint and sink.
type Host struct {
	deps HostDeps

	// approvalMu orders every write of launch approvals: explicit approvals, import saves and hand-edit acceptance.
	// It is taken before mu, never after.
	approvalMu sync.Mutex
	// importMu serializes import saves, which do file and keychain work and so never hold mu.
	importMu sync.Mutex
	// credentialMu orders writes of credential items: rotations and import promotions.
	credentialMu sync.Mutex
	// grantsMu makes every change of a server's grant list one read-modify-write: an add, a revoke and the pruning of a
	// changed definition's grants never write back a list another of them changed meanwhile.
	grantsMu     sync.Mutex
	mu           sync.Mutex
	shuttingDown bool
	generations  map[string]*generation
	restarts     map[string]*restartRecord
	epochs       map[string]uint64
	known        map[string]knownTools
	failures     map[string]string
	previews     map[string]ImportPreview
	teardowns    teardownTracker
	overviews    map[string]cachedOverview
	// rotating counts the credential rotations in progress per server; no generation starts while one runs.
	rotating map[string]int
	// signIns is each server's OAuth sign-in state (oauth_state.go).
	signIns map[string]*signInState
	// beforeRefusalCheck, set only by tests, runs when a 401 of a signed-in server has arrived and before it is checked
	// against the stored bearer, so a test can hold it there while another bearer is installed.
	beforeRefusalCheck func()
}

// NewHost returns a host with no running servers.
func NewHost(deps HostDeps) *Host {
	return &Host{
		deps: deps, generations: map[string]*generation{}, restarts: map[string]*restartRecord{}, epochs: map[string]uint64{},
		known: map[string]knownTools{}, failures: map[string]string{}, previews: map[string]ImportPreview{},
		rotating: map[string]int{}, signIns: map[string]*signInState{},
	}
}

// Started is a running server as Start found or started it, with the fingerprints its grants must match.
type Started struct {
	ServerID            string
	Tools               []ToolDefinition
	LaunchFingerprint   string
	BindingsFingerprint string
	generation          *generation
}

// Tool returns the listed tool called name.
func (s Started) Tool(name string) (ToolDefinition, bool) {
	for _, tool := range s.Tools {
		if tool.Name == name {
			return tool, true
		}
	}
	return ToolDefinition{}, false
}

// Start rereads mcp.json, recomputes the server's plan, checks its approval and credential bindings, and returns its
// live generation or starts a new one. A generation of another plan, other bindings or another timeout is retired.
func (h *Host) Start(ctx context.Context, serverID string) (Started, error) {
	prepared, err := h.prepare(ctx, serverID)
	if err != nil {
		return Started{}, err
	}
	return h.launch(ctx, prepared)
}

func (h *Host) launch(ctx context.Context, prepared preparedStart) (Started, error) {
	gen, err := h.liveGeneration(ctx, prepared)
	if err != nil {
		return Started{}, err
	}
	return Started{
		ServerID: prepared.server.ID, Tools: gen.toolList(), LaunchFingerprint: prepared.launch,
		BindingsFingerprint: prepared.bindings, generation: gen,
	}, nil
}

// liveGeneration returns the server's ready or starting generation for the prepared start, or installs a new one and
// runs its startup. Install, reuse and the retirement of a replaced generation are one transition of the owner.
func (h *Host) liveGeneration(ctx context.Context, prepared preparedStart) (*generation, error) {
	gen, created, teardown, err := h.installGeneration(ctx, prepared)
	teardown()
	if err != nil {
		return nil, err
	}
	if created {
		session, tools, startErr := connectAndList(gen.startContext(), func(ctx context.Context) (toolSession, error) {
			return h.connect(ctx, prepared, gen)
		})
		h.recordStartup(gen, session, tools, startErr)
	}
	if err := gen.await(ctx); err != nil {
		return nil, err
	}
	return gen, nil
}

// connect starts the server. The generation is the launch gate of a program's creation and admits every HTTP
// request, so a generation retired meanwhile, or one whose credential rotated, lends nothing.
func (h *Host) connect(ctx context.Context, prepared preparedStart, gen *generation) (toolSession, error) {
	toolsChanged := func() { safego.Go("toolservers.tools-changed", func(context.Context) { h.toolsChanged(gen) }) }
	if prepared.plan.Transport == TransportHTTP {
		return connectHTTP(ctx, h.deps.HTTP, prepared.plan, prepared.credentials, httpHooks{
			admit: gen.admitRequest, answered: gen.serverAnswered, onEnd: gen.sessionEnded, toolsChanged: toolsChanged,
		})
	}
	return connectStdio(ctx, h.deps.Programs, prepared.plan, prepared.credentials, gen, gen.sessionEnded, toolsChanged)
}

// ResetFailures clears a server's failure records, as testing or editing it does.
func (h *Host) ResetFailures(serverID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id := range h.restarts {
		if strings.HasPrefix(id, serverID+"\x00") {
			delete(h.restarts, id)
		}
	}
}

// Retire stops a server's generation, as disable, remove and reconfigure do, and refuses every start prepared before.
func (h *Host) Retire(serverID string) {
	h.mu.Lock()
	teardown := h.retireServerLocked(serverID)
	h.mu.Unlock()
	teardown()
}

// RetireAll is shutdown: it first closes the shared admission gate, so no generation launches or sends another
// request, then retires every generation, refuses every later start, and returns once every teardown still running
// (its own, an idle sweep's, a retired startup's) has stopped its process.
func (h *Host) RetireAll() {
	deadline := time.NewTimer(quitWait)
	defer deadline.Stop()
	h.mu.Lock()
	h.shuttingDown = true
	teardowns := make([]func(), 0, len(h.generations))
	for serverID := range h.generations {
		teardowns = append(teardowns, h.retireServerLocked(serverID))
	}
	h.mu.Unlock()
	for _, teardown := range teardowns {
		safego.Go("toolservers.quit-teardown", func(context.Context) { teardown() })
	}
	h.teardowns.waitUntil(deadline.C)
}

// RotateCredential publishes a new value for a credential. Under the host lock it first marks the server as rotating and
// retires its generation, so from then on no start, request or call can use the old value; the keychain write then
// runs outside the host lock, under the credential lock, and the mark is cleared after it, whether it succeeded or
// not. A failed write leaves the old item and its binding as they were.
func (h *Host) RotateCredential(plan LaunchPlan, sink Sink, reference Reference, value []byte) error {
	return h.whileRotating(plan.ServerID, false, func() error {
		return StoreCredential(h.deps.Keychain, h.deps.Ledger, plan, sink, reference, value)
	})
}

func (h *Host) retireServerLocked(serverID string) func() {
	h.epochs[serverID]++
	gen := h.generations[serverID]
	delete(h.generations, serverID)
	if gen == nil {
		return func() {}
	}
	return h.retireGenerationLocked(gen)
}

// retireGenerationLocked retires gen and returns its teardown, counted as running until its process has stopped. A
// generation still starting is also counted until its startup has cleaned up what it started.
func (h *Host) retireGenerationLocked(gen *generation) func() {
	if gen.state == generationStarting && !gen.startupTracked {
		gen.startupTracked = true
		h.teardowns.begin()
	}
	return h.teardowns.tracked(gen.retireLocked())
}
