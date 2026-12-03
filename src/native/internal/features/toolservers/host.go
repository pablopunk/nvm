package toolservers

import (
	"context"
	"strings"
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
			h.restartRecordLocked(serverID, existing.key).recordFailure(h.deps.Clock.Now())
		}
		delete(h.generations, serverID)
	}
	if err := h.restartRecordLocked(serverID, prepared.key()).blocked(h.deps.Clock.Now()); err != nil {
		h.mu.Unlock()
		retireIfPresent(existing)
		return nil, err
	}
	gen := newGeneration(serverID, prepared.key(), prepared.server.Timeout)
	h.generations[serverID] = gen
	h.mu.Unlock()
	retireIfPresent(existing)

	gen.runStartup(ctx, func(ctx context.Context) (toolSession, error) {
		return h.connect(ctx, prepared, gen)
	})
	if err := gen.await(ctx); err != nil {
		h.forgetFailedGeneration(gen)
		return nil, err
	}
	return gen, nil
}

// connect starts the server. The generation is the launch gate of a program's creation and admits every HTTP
// request that carries credentials, so a generation retired meanwhile lends nothing.
func (h *Host) connect(ctx context.Context, prepared preparedStart, gen *generation) (toolSession, error) {
	if prepared.plan.Transport == TransportHTTP {
		return connectHTTP(ctx, h.deps.HTTP, prepared.plan, prepared.credentials, gen.admit)
	}
	return connectStdio(ctx, h.deps.Programs, prepared.plan, prepared.credentials, gen)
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
	h.restartRecordLocked(gen.serverID, gen.key).recordFailure(h.deps.Clock.Now())
}

// restartRecordLocked is the failure record of one server under one generation identity: an edit, a rebinding or a
// rotation starts a fresh record, while repeated failures of the same identity back off.
func (h *Host) restartRecordLocked(serverID, key string) *restartRecord {
	id := restartRecordID(serverID, key)
	record := h.restarts[id]
	if record == nil {
		record = &restartRecord{}
		h.restarts[id] = record
	}
	return record
}

func restartRecordID(serverID, key string) string {
	return serverID + "\x00" + key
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
	h.epochs[serverID]++
	gen := h.generations[serverID]
	delete(h.generations, serverID)
	h.mu.Unlock()
	retireIfPresent(gen)
}

// RetireAll stops every generation, as quitting the app does, and refuses every start prepared before. Every
// generation is marked retired before any is torn down, so none launches or lends while another closes.
func (h *Host) RetireAll() {
	h.mu.Lock()
	h.allEpoch++
	generations := h.generations
	h.generations = map[string]*generation{}
	h.mu.Unlock()
	teardowns := make([]func(), 0, len(generations))
	for _, gen := range generations {
		teardowns = append(teardowns, gen.markRetired())
	}
	for _, teardown := range teardowns {
		teardown()
	}
}

// RotateCredential publishes a new value for a credential and retires the running generation, so no call made after
// the rotation uses a session or a grant of the old value.
func (h *Host) RotateCredential(plan LaunchPlan, sink Sink, reference Reference, value []byte) error {
	if err := StoreCredential(h.deps.Keychain, h.deps.Ledger, plan, sink, reference, value); err != nil {
		return err
	}
	h.Retire(plan.ServerID)
	return nil
}
