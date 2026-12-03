package toolservers

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// Start refusals.
var (
	ErrUnknownServer  = errors.New("no such server")
	ErrServerDisabled = errors.New("the server is disabled")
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
// launch fingerprint and every credential it would lend is bound to that fingerprint and sink.
type Host struct {
	deps        HostDeps
	mu          sync.Mutex
	generations map[string]*generation
	restarts    map[string]*restartRecord
}

// NewHost returns a host with no running servers.
func NewHost(deps HostDeps) *Host {
	return &Host{deps: deps, generations: map[string]*generation{}, restarts: map[string]*restartRecord{}}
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
// live generation or starts a new one. A generation of another plan or other bindings is retired first.
func (h *Host) Start(ctx context.Context, serverID string) (Started, error) {
	config, err := h.deps.File.Read()
	if err != nil {
		return Started{}, err
	}
	server, ok := config.Server(serverID)
	if !ok {
		return Started{}, fmt.Errorf("%w: %q", ErrUnknownServer, serverID)
	}
	if server.Disabled {
		return Started{}, ErrServerDisabled
	}
	plan, err := BuildLaunchPlan(ctx, h.deps.Programs, server)
	if err != nil {
		return Started{}, err
	}
	if err := checkLaunchApproval(h.deps.Ledger, plan); err != nil {
		return Started{}, err
	}
	credentials, err := resolveCredentials(h.deps.Ledger, h.deps.Keychain, plan)
	if err != nil {
		return Started{}, err
	}
	launch := plan.Fingerprint()
	bindings := bindingsFingerprint(h.deps.Ledger.CredentialBindings(serverID), launch)
	gen, err := h.liveGeneration(ctx, server, launch+"/"+bindings, func(ctx context.Context) (toolSession, error) {
		return h.connect(ctx, plan, credentials)
	})
	if err != nil {
		return Started{}, err
	}
	return Started{ServerID: serverID, Tools: gen.toolList(), LaunchFingerprint: launch, BindingsFingerprint: bindings, generation: gen}, nil
}

func (h *Host) connect(ctx context.Context, plan LaunchPlan, credentials map[Sink]string) (toolSession, error) {
	if plan.Transport == TransportHTTP {
		return connectHTTP(ctx, h.deps.HTTP, plan, credentials)
	}
	return connectStdio(ctx, h.deps.Programs, plan, credentials)
}

// liveGeneration returns the server's generation for key, sharing one startup among concurrent callers.
func (h *Host) liveGeneration(ctx context.Context, server ServerConfig, key string, connect func(context.Context) (toolSession, error)) (*generation, error) {
	h.mu.Lock()
	existing := h.generations[server.ID]
	if existing != nil && existing.key == key && !existing.ended() {
		h.mu.Unlock()
		return existing, existing.await(ctx)
	}
	if existing != nil {
		if existing.ended() {
			h.restartRecordLocked(server.ID).recordFailure(h.deps.Clock.Now())
		}
		delete(h.generations, server.ID)
	}
	if err := h.restartRecordLocked(server.ID).blocked(h.deps.Clock.Now()); err != nil {
		h.mu.Unlock()
		retireIfPresent(existing)
		return nil, err
	}
	gen := newGeneration(server.ID, key, server.Timeout)
	h.generations[server.ID] = gen
	h.mu.Unlock()
	retireIfPresent(existing)

	gen.runStartup(context.WithoutCancel(ctx), connect)
	if err := gen.await(ctx); err != nil {
		h.forgetFailedGeneration(gen)
		return nil, err
	}
	return gen, nil
}

func retireIfPresent(gen *generation) {
	if gen != nil {
		gen.retire()
	}
}

func (h *Host) forgetFailedGeneration(gen *generation) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.generations[gen.serverID] == gen {
		delete(h.generations, gen.serverID)
	}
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

// ResetFailures clears a server's failure record, as testing or editing it does.
func (h *Host) ResetFailures(serverID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.restarts, serverID)
}

// Retire stops a server's generation, as disable, remove and reconfigure do.
func (h *Host) Retire(serverID string) {
	h.mu.Lock()
	gen := h.generations[serverID]
	delete(h.generations, serverID)
	h.mu.Unlock()
	retireIfPresent(gen)
}

// RetireAll stops every generation, as quitting the app does.
func (h *Host) RetireAll() {
	h.mu.Lock()
	generations := h.generations
	h.generations = map[string]*generation{}
	h.mu.Unlock()
	for _, gen := range generations {
		gen.retire()
	}
}
