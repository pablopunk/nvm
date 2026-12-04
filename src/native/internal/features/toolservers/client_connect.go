package toolservers

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// pinnedProtocolVersion is the MCP version Nevermind asks for. From 2026-07-28 on, the SDK's CallTool lists tools
// and retries a call by itself after a header mismatch, outside the host's discovery bounds, definition checks and
// grants; so a server must settle on one of hostControlledProtocolVersions or the start is refused.
const pinnedProtocolVersion = "2025-11-25"

var hostControlledProtocolVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

// ErrProtocolVersion means the server settled on a protocol version the host does not drive itself.
var ErrProtocolVersion = errors.New("the server chose a protocol version the host does not support")

// newMCPClient returns an SDK client that advertises no capabilities: no sampling, roots or elicitation. It listens
// for tools/list_changed, which toolsChanged answers.
func newMCPClient(toolsChanged func()) *mcp.Client {
	return mcp.NewClient(&mcp.Implementation{Name: clientName, Version: "1"}, &mcp.ClientOptions{
		Capabilities: &mcp.ClientCapabilities{},
		ToolListChangedHandler: func(context.Context, *mcp.ToolListChangedRequest) {
			if toolsChanged != nil {
				toolsChanged()
			}
		},
	})
}

// connectStdio starts the approved program with the plan's env plus its resolved env credentials, and talks to it
// over its standard streams. The generation's gate admits the process creation. The port's stdout is already line-framed; the SDK's own frame cap is set to the
// same bound as a second guard.
func connectStdio(ctx context.Context, programs platform.LocalPrograms, plan LaunchPlan, credentials map[Sink]string, gate platform.LaunchGate, onEnd, toolsChanged func()) (toolSession, error) {
	env := map[string]string{}
	for name, value := range plan.Env {
		env[name] = value
	}
	for sink, value := range credentials {
		if sink.Kind == SinkEnv {
			env[sink.Name] = value
		}
	}
	program, err := programs.Start(ctx, platform.LocalProgramSpec{Identity: *plan.Program, Args: plan.Args, Dir: plan.Dir, Env: env, Gate: gate})
	if err != nil {
		return nil, err
	}
	transport := &mcp.IOTransport{Reader: program.Stdout(), Writer: program.Stdin(), MaxLineLength: platform.MaxLocalProgramFrameBytes}
	return connectSession(ctx, transport, program, onEnd, toolsChanged, true)
}

// connectHTTP talks Streamable HTTP to the plan's exact target through a client bound to it. admit runs before every
// request, so a retired generation sends no credential-bearing request. The standalone GET stream is off: v1 takes no
// server-initiated messages, and the SDK opens and retries that stream inside Connect on a context nothing can
// cancel until Connect returns, so a server that never answers it could hold a start past its retirement.
func connectHTTP(ctx context.Context, port platform.ToolServerHTTP, plan LaunchPlan, credentials map[Sink]string, hooks httpHooks) (toolSession, error) {
	headers := map[string]string{}
	for name, value := range plan.Headers {
		headers[name] = value
	}
	for sink, value := range credentials {
		if sink.Kind == SinkHeader {
			headers[sink.Name] = value
		}
	}
	client := port.Client(platform.ToolServerBinding{Target: *plan.Target, Headers: headers, Admit: hooks.admit, Unauthorized: hooks.unauthorized})
	transport := &mcp.StreamableClientTransport{
		Endpoint:             plan.Target.URL,
		HTTPClient:           client,
		MaxEventSize:         platform.MaxToolServerEventBytes,
		DisableStandaloneSSE: true,
	}
	return connectSession(ctx, transport, nil, hooks.onEnd, hooks.toolsChanged, false)
}

// httpHooks are what a generation hears from its HTTP session: admit runs before every request, unauthorized on every
// 401, onEnd once the connection is gone and toolsChanged on tools/list_changed.
type httpHooks struct {
	admit        func(method string) (platform.RequestScope, error)
	unauthorized func(challenges []string)
	onEnd        func()
	toolsChanged func()
}

// sessionCloseMethod is the HTTP method that ends a Streamable HTTP session.
const sessionCloseMethod = "DELETE"

// connectSession initializes the session. onEnd runs once its connection is gone, before the session reports its end;
// toolsChanged runs when the server says its tool list changed. hearsServerMessages says whether the transport carries
// server-initiated messages at all: the HTTP transport runs without the standalone stream, so it never does.
func connectSession(ctx context.Context, transport mcp.Transport, program platform.LocalProgram, onEnd, toolsChanged func(), hearsServerMessages bool) (toolSession, error) {
	initCtx, cancel := context.WithTimeout(ctx, InitializeTimeout)
	defer cancel()
	session, err := newMCPClient(toolsChanged).Connect(initCtx, transport, &mcp.ClientSessionOptions{ProtocolVersion: pinnedProtocolVersion})
	if err == nil {
		err = checkNegotiatedProtocol(session)
		if err != nil {
			_ = session.Close()
		}
	}
	if err != nil {
		if program != nil {
			_ = program.Stop()
		}
		return nil, err
	}
	connected := &sdkToolSession{
		notifies: hearsServerMessages && announcesToolListChanges(session),
		session:  session, program: program, onEnd: onEnd, done: make(chan struct{}),
	}
	safego.Go("toolservers.session", connected.waitForEnd)
	return connected, nil
}

// announcesToolListChanges reports whether the server said it sends tools/list_changed.
func announcesToolListChanges(session *mcp.ClientSession) bool {
	result := session.InitializeResult()
	return result != nil && result.Capabilities != nil && result.Capabilities.Tools != nil && result.Capabilities.Tools.ListChanged
}

func checkNegotiatedProtocol(session *mcp.ClientSession) error {
	result := session.InitializeResult()
	if result == nil || !slices.Contains(hostControlledProtocolVersions, result.ProtocolVersion) {
		version := ""
		if result != nil {
			version = result.ProtocolVersion
		}
		return fmt.Errorf("%w: %q", ErrProtocolVersion, version)
	}
	return nil
}
