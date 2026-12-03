package toolservers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

// MaxCallsInFlight is how many calls one server runs at once; more wait for a free slot.
const MaxCallsInFlight = 4

// Generation errors.
var (
	ErrRetired        = errors.New("the server was stopped, so the call's result was dropped")
	ErrOutcomeUnknown = errors.New("outcome unknown: the connection broke after the call was sent")
)

// generation is one start of a server, tied to one launch fingerprint and one set of credential bindings. All first
// calls share its single startup. Retiring it refuses new calls, cancels the calls in flight and drops their late
// results. A call whose outcome is unknown is reported as such and never replayed.
type generation struct {
	serverID string
	key      string
	timeout  time.Duration
	ready    chan struct{}
	slots    chan struct{}

	mu       sync.Mutex
	session  toolSession
	tools    []ToolDefinition
	startErr error
	retired  bool
	inflight map[int]context.CancelFunc
	nextCall int
}

func newGeneration(serverID, key string, timeout time.Duration) *generation {
	return &generation{
		serverID: serverID, key: key, timeout: timeout,
		ready: make(chan struct{}), slots: make(chan struct{}, MaxCallsInFlight), inflight: map[int]context.CancelFunc{},
	}
}

// runStartup connects and lists the tools once. A generation retired during startup closes what it connected.
func (g *generation) runStartup(ctx context.Context, connect func(context.Context) (toolSession, error)) {
	session, err := connect(ctx)
	var tools []ToolDefinition
	if err == nil {
		tools, err = session.listTools(ctx)
		if err != nil {
			session.close()
			session = nil
		}
	}
	g.mu.Lock()
	if g.retired && session != nil {
		session.close()
		session, err = nil, ErrRetired
	}
	g.session, g.tools, g.startErr = session, tools, err
	g.mu.Unlock()
	close(g.ready)
}

// await waits for the shared startup.
func (g *generation) await(ctx context.Context) error {
	select {
	case <-g.ready:
	case <-ctx.Done():
		return ctx.Err()
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.startErr
}

// ended reports whether the server's connection is gone: it crashed or was closed.
func (g *generation) ended() bool {
	select {
	case <-g.ready:
	default:
		return false
	}
	g.mu.Lock()
	session := g.session
	g.mu.Unlock()
	if session == nil {
		return true
	}
	select {
	case <-session.ended():
		return true
	default:
		return false
	}
}

func (g *generation) toolList() []ToolDefinition {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]ToolDefinition(nil), g.tools...)
}

// call runs one tool call on this generation.
func (g *generation) call(ctx context.Context, name string, arguments json.RawMessage) (ToolResult, error) {
	if err := g.await(ctx); err != nil {
		return ToolResult{}, err
	}
	select {
	case g.slots <- struct{}{}:
	case <-ctx.Done():
		return ToolResult{}, ctx.Err()
	}
	defer func() { <-g.slots }()
	callCtx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()
	id, session, ok := g.register(cancel)
	if !ok {
		return ToolResult{}, ErrRetired
	}
	result, err := session.callTool(callCtx, name, arguments)
	if g.unregisterAndCheckRetired(id) {
		return ToolResult{}, ErrRetired
	}
	if err != nil {
		return ToolResult{}, classifyCallError(ctx, err)
	}
	return result, nil
}

func (g *generation) register(cancel context.CancelFunc) (int, toolSession, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.retired || g.session == nil {
		return 0, nil, false
	}
	g.nextCall++
	g.inflight[g.nextCall] = cancel
	return g.nextCall, g.session, true
}

func (g *generation) unregisterAndCheckRetired(id int) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.inflight, id)
	return g.retired
}

// retire stops the generation: new calls are refused, calls in flight are cancelled and their results dropped.
func (g *generation) retire() {
	g.mu.Lock()
	if g.retired {
		g.mu.Unlock()
		return
	}
	g.retired = true
	cancels := make([]context.CancelFunc, 0, len(g.inflight))
	for _, cancel := range g.inflight {
		cancels = append(cancels, cancel)
	}
	session := g.session
	g.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	if session != nil {
		session.close()
	}
}

// classifyCallError keeps a server's own error answer and the caller's cancellation as they are. Any other failure
// happened after the request was sent, so whether the tool ran is unknown.
func classifyCallError(ctx context.Context, err error) error {
	var answered *jsonrpc.Error
	if errors.As(err, &answered) {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fmt.Errorf("%w: %v", ErrOutcomeUnknown, err)
}
