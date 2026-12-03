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

	launchMu      sync.Mutex
	mu            sync.Mutex
	session       toolSession
	tools         []ToolDefinition
	startErr      error
	retired       bool
	cancelStartup context.CancelFunc
	inflight      map[int]context.CancelFunc
	nextCall      int
}

func newGeneration(serverID, key string, timeout time.Duration) *generation {
	return &generation{
		serverID: serverID, key: key, timeout: timeout,
		ready: make(chan struct{}), slots: make(chan struct{}, MaxCallsInFlight), inflight: map[int]context.CancelFunc{},
	}
}

// runStartup connects and lists the tools once. Retiring the generation cancels the startup, and a session that
// connected anyway is closed.
func (g *generation) runStartup(ctx context.Context, connect func(context.Context) (toolSession, error)) {
	startCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	g.mu.Lock()
	if g.retired {
		g.mu.Unlock()
		g.finishStartup(nil, nil, ErrRetired)
		return
	}
	g.cancelStartup = cancel
	g.mu.Unlock()
	session, tools, err := connectAndList(startCtx, connect)
	g.finishStartup(session, tools, err)
}

func connectAndList(ctx context.Context, connect func(context.Context) (toolSession, error)) (toolSession, []ToolDefinition, error) {
	session, err := connect(ctx)
	if err != nil {
		return nil, nil, err
	}
	tools, err := session.listTools(ctx)
	if err != nil {
		session.close()
		return nil, nil, err
	}
	return session, tools, nil
}

func (g *generation) finishStartup(session toolSession, tools []ToolDefinition, err error) {
	g.mu.Lock()
	g.cancelStartup = nil
	if g.retired {
		if session != nil {
			session.close()
		}
		session, tools, err = nil, nil, ErrRetired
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

// admit refuses once the generation is retired. It runs before credentials are lent.
func (g *generation) admit() error {
	if g.isRetired() {
		return ErrRetired
	}
	return nil
}

func (g *generation) isRetired() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.retired
}

func (g *generation) toolList() []ToolDefinition {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]ToolDefinition(nil), g.tools...)
}

// call runs one tool call on this generation. admitCall runs once the call has a slot, so a call that queued behind
// others is checked against grants as they are when it runs.
func (g *generation) call(ctx context.Context, name string, arguments json.RawMessage, admitCall func() error) (ToolResult, error) {
	if err := g.await(ctx); err != nil {
		return ToolResult{}, err
	}
	select {
	case g.slots <- struct{}{}:
	case <-ctx.Done():
		return ToolResult{}, ctx.Err()
	}
	defer func() { <-g.slots }()
	if admitCall != nil {
		if err := admitCall(); err != nil {
			return ToolResult{}, err
		}
	}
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

// Enter is the generation's launch gate: it refuses once the generation is retired, and otherwise holds retirement
// off until the process it admits exists, so a retirement either prevents the process or stops it.
func (g *generation) Enter() (func(), error) {
	g.launchMu.Lock()
	if g.isRetired() {
		g.launchMu.Unlock()
		return nil, ErrRetired
	}
	return g.launchMu.Unlock, nil
}

// retire stops the generation: new calls are refused, calls in flight are cancelled and their results dropped.
func (g *generation) retire() {
	g.markRetired()()
}

// markRetired refuses every new launch, call and credential-bearing request at once, and returns the teardown that
// cancels the startup and the calls in flight and closes the session. RetireAll marks every generation before it
// tears any of them down.
func (g *generation) markRetired() (teardown func()) {
	g.launchMu.Lock()
	defer g.launchMu.Unlock()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.retired {
		return func() {}
	}
	g.retired = true
	cancels := make([]context.CancelFunc, 0, len(g.inflight)+1)
	if g.cancelStartup != nil {
		cancels = append(cancels, g.cancelStartup)
	}
	for _, cancel := range g.inflight {
		cancels = append(cancels, cancel)
	}
	session := g.session
	return func() {
		for _, cancel := range cancels {
			cancel()
		}
		if session != nil {
			session.close()
		}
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
