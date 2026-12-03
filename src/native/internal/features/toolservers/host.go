package toolservers

import (
	"context"
	"sync"

	"github.com/pablopunk/nvm/native/internal/platform"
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
}

// Host owns the running servers. Start is the only authorized startup path: discovery, Test, restarts and every call
// go through it, and it starts nothing and lends nothing unless the current config's plan matches the approved
// launch fingerprint and every credential it would lend is bound to that fingerprint and sink. Retiring a server
// moves its epoch, so a start prepared before the retirement installs nothing after it.
type Host struct {
	deps        HostDeps
	mu          sync.Mutex
	generations map[string]*generation
	restarts    map[string]*restartRecord
	epochs      map[string]uint64
	allEpoch    uint64
}

// NewHost returns a host with no running servers.
func NewHost(deps HostDeps) *Host {
	return &Host{
		deps: deps, generations: map[string]*generation{}, restarts: map[string]*restartRecord{}, epochs: map[string]uint64{},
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

// liveGeneration returns the server's generation for the prepared start, sharing one startup among concurrent
// callers. The check that no retirement happened since prepare and the install of a new generation happen under one
// lock, so Retire either refuses this start or retires what it installed.
func (h *Host) liveGeneration(ctx context.Context, prepared preparedStart) (*generation, error) {
	serverID := prepared.server.ID
	h.mu.Lock()
	if h.epochMarkLocked(serverID) != prepared.epoch {
		h.mu.Unlock()
		return nil, ErrRetired
	}
	existing := h.generations[serverID]
	if existing != nil && existing.key == prepared.key() && !existing.ended() {
		h.mu.Unlock()
		return existing, existing.await(ctx)
	}
	if existing != nil {
		if existing.ended() {
			h.restartRecordLocked(serverID).recordFailure(h.deps.Clock.Now())
		}
		delete(h.generations, serverID)
	}
	if err := h.restartRecordLocked(serverID).blocked(h.deps.Clock.Now()); err != nil {
		h.mu.Unlock()
		retireIfPresent(existing)
		return nil, err
	}
	gen := newGeneration(serverID, prepared.key(), prepared.server.Timeout)
	h.generations[serverID] = gen
	h.mu.Unlock()
	retireIfPresent(existing)

	gen.runStartup(ctx, func(ctx context.Context) (toolSession, error) {
		return h.connect(ctx, prepared, gen.admit)
	})
	if err := gen.await(ctx); err != nil {
		h.forgetFailedGeneration(gen)
		return nil, err
	}
	return gen, nil
}

// connect starts the server. admit runs before the program starts with its credentials and before every HTTP
// request that carries them, so a generation retired meanwhile lends nothing.
func (h *Host) connect(ctx context.Context, prepared preparedStart, admit func() error) (toolSession, error) {
	if prepared.plan.Transport == TransportHTTP {
		return connectHTTP(ctx, h.deps.HTTP, prepared.plan, prepared.credentials, admit)
	}
	return connectStdio(ctx, h.deps.Programs, prepared.plan, prepared.credentials, admit)
}

func retireIfPresent(gen *generation) {
	if gen != nil {
		gen.retire()
	}
}

// forgetFailedGeneration drops a generation whose startup failed. Only the current generation's failure counts
// toward the restart backoff; an obsolete one failed because it was replaced or retired.
func (h *Host) forgetFailedGeneration(gen *generation) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.generations[gen.serverID] != gen || gen.isRetired() {
		return
	}
	delete(h.generations, gen.serverID)
	h.restartRecordLocked(gen.serverID).recordFailure(h.deps.Clock.Now())
}

func (h *Host) restartRecordLocked(serverID string) *restartRecord {
	record := h.restarts[serverID]
	if record == nil {
		record = &restartRecord{}
		h.restarts[serverID] = record
	}
	return record
}

// epochMark is the server's retirement count together with the count of RetireAll.
type epochMark struct {
	server, all uint64
}

func (h *Host) epochMarkLocked(serverID string) epochMark {
	return epochMark{server: h.epochs[serverID], all: h.allEpoch}
}

func (h *Host) currentEpoch(serverID string) epochMark {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.epochMarkLocked(serverID)
}

// ResetFailures clears a server's failure record, as testing or editing it does.
func (h *Host) ResetFailures(serverID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.restarts, serverID)
}

// Retire stops a server's generation, as disable, remove and reconfigure do, and refuses every start prepared before.
func (h *Host) Retire(serverID string) {
	h.mu.Lock()
	h.epochs[serverID]++
	gen := h.generations[serverID]
	delete(h.generations, serverID)
	h.mu.Unlock()
	retireIfPresent(gen)
}

// RetireAll stops every generation, as quitting the app does, and refuses every start prepared before.
func (h *Host) RetireAll() {
	h.mu.Lock()
	h.allEpoch++
	generations := h.generations
	h.generations = map[string]*generation{}
	h.mu.Unlock()
	for _, gen := range generations {
		gen.retire()
	}
}
