package toolservers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// MaxCallsInFlight is how many calls one server runs at once; more wait for a free slot.
const MaxCallsInFlight = 4

// Generation errors.
var (
	ErrRetired        = errors.New("the server was stopped, so the call's result was dropped")
	ErrOutcomeUnknown = errors.New("outcome unknown: the connection broke after the call was sent")
)

// generationState is where a generation is in its life. Only the host's state owner moves it.
type generationState int

const (
	generationStarting generationState = iota
	generationReady
	generationFailed
	generationEnded
	generationRetired
)

// generation is one start of a server, tied to one launch fingerprint, one set of credential bindings and one call
// timeout. All of its mutable fields are owned by the host: they are read and changed only under the host's lock,
// so a launch, a request, a call, a rotation and a retirement see one order of events. ready closes once the startup
// outcome is recorded.
type generation struct {
	host     *Host
	serverID string
	key      string
	launch   string
	bindings string
	timeout  time.Duration
	ready    chan struct{}
	slots    chan struct{}
	aborted  chan struct{}

	state         generationState
	startCtx      context.Context
	session       toolSession
	tools         []ToolDefinition
	startErr      error
	cancelStartup context.CancelFunc
	inflight      map[int]context.CancelFunc
	nextCall      int
	users         int
	lastActive    time.Time
	// secrets are the credential values this generation lends; server output is scrubbed of them before it leaves.
	secrets []string
	// startupTracked marks a generation retired while starting: quit waits until its startup has cleaned up.
	startupTracked bool
	// oauth is the sign-in each request lends, read and refreshed per request; signInPlan is the plan of a server that
	// can sign in, so a 401 records that it needs one. unauthorized counts the 401s the server answered.
	oauth        *oauthLease
	signInPlan   *LaunchPlan
	unauthorized int
}

func newGeneration(host *Host, prepared preparedStart) *generation {
	return &generation{
		host: host, serverID: prepared.server.ID, key: prepared.key(), launch: prepared.launch, bindings: prepared.bindings,
		timeout: prepared.server.Timeout, ready: make(chan struct{}), slots: make(chan struct{}, MaxCallsInFlight),
		aborted:  make(chan struct{}),
		inflight: map[int]context.CancelFunc{},
		secrets:  prepared.secrets,
		oauth:    prepared.oauth, signInPlan: signInPlanOf(prepared.plan),
	}
}

// signInPlanOf is plan when it can carry a sign-in.
func signInPlanOf(plan LaunchPlan) *LaunchPlan {
	if !planTakesOAuth(plan) {
		return nil
	}
	return &plan
}

func connectAndList(ctx context.Context, connect func(context.Context) (toolSession, error)) (toolSession, []ToolDefinition, error) {
	session, err := connect(ctx)
	if err != nil {
		return nil, nil, err
	}
	tools, err := session.listTools(ctx)
	if err != nil {
		session.close()
		waitForSessionEnd(session)
		return nil, nil, err
	}
	return session, tools, nil
}

// startContext is the context of the startup, which retirement cancels. Only the creator of the generation reads it.
func (g *generation) startContext() context.Context {
	return g.startCtx
}

// await waits for the recorded startup outcome.
func (g *generation) await(ctx context.Context) error {
	select {
	case <-g.ready:
	case <-ctx.Done():
		return ctx.Err()
	}
	g.host.mu.Lock()
	defer g.host.mu.Unlock()
	return g.startErr
}

// recordedTool is the definition the generation records now for name.
func (g *generation) recordedTool(name string) (ToolDefinition, bool) {
	for _, tool := range g.toolList() {
		if tool.Name == name {
			return tool, true
		}
	}
	return ToolDefinition{}, false
}

func (g *generation) toolList() []ToolDefinition {
	g.host.mu.Lock()
	defer g.host.mu.Unlock()
	return append([]ToolDefinition(nil), g.tools...)
}

// Enter is the generation's launch gate; the host admits the process creation and holds every transition off until
// the process exists.
func (g *generation) Enter() (func(), error) {
	return g.host.admitLaunch(g)
}

// admitRequest asks the host to admit one HTTP request of this generation and returns what ends it.
func (g *generation) admitRequest(method string) (platform.RequestScope, error) {
	return g.host.admitRequest(g, method)
}

// serverAnswered hears every answer of the server: a 401 is a refusal of the bearer it carried (it never starts a
// sign-in: only the user does, from MCP Servers), and a success shows the bearer works.
func (g *generation) serverAnswered(answer platform.ToolServerAnswer) {
	switch {
	case answer.Status == statusUnauthorized:
		g.host.recordUnauthorized(g, challengeOf(answer.Challenges), answer.Authorization)
	case answer.Status/100 == 2 && g.oauth != nil:
		g.host.bearerAccepted(g.serverID, answer.Authorization)
	}
}

// sessionEnded is called once the session's connection is gone, before anyone waiting on it learns so.
func (g *generation) sessionEnded() {
	g.host.recordSessionEnd(g)
}

// call runs one tool call on this generation. admitCall runs once the call has a slot, so a call that queued behind
// others is checked against grants as they are when it runs.
func (g *generation) call(ctx context.Context, name string, arguments json.RawMessage, admitCall func() error) (ToolResult, error) {
	if err := g.await(ctx); err != nil {
		return ToolResult{}, err
	}
	defer g.host.beginUse(g)()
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
	id, session, err := g.host.registerCall(g, cancel)
	if err != nil {
		return ToolResult{}, err
	}
	refusalsBefore := g.host.unauthorizedCount(g)
	result, err := session.callTool(callCtx, name, arguments)
	if err != nil && g.host.unauthorizedCount(g) > refusalsBefore {
		g.host.unregisterCall(g, id)
		return ToolResult{}, ErrNeedsSignIn
	}
	if g.host.unregisterCall(g, id) {
		return ToolResult{}, ErrRetired
	}
	if err != nil {
		return ToolResult{}, classifyCallError(ctx, err)
	}
	return result, nil
}

// retireLocked moves the generation to retired and returns the teardown that cancels its startup and calls and closes
// its session. The caller holds the host's lock and runs the teardown after releasing it.
func (g *generation) retireLocked() (teardown func()) {
	if g.state == generationRetired {
		return func() {}
	}
	g.state = generationRetired
	close(g.aborted)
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
			waitForSessionEnd(session)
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

// statusUnauthorized is HTTP 401, the server refusing the credential a request carried.
const statusUnauthorized = 401
