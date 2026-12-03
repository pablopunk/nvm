package toolservers

import (
	"context"
	"encoding/json"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// Discovery bounds and startup timeouts.
const (
	MaxToolPages      = 10
	MaxToolsPerServer = 512
	InitializeTimeout = 30 * time.Second
	ListToolsTimeout  = 15 * time.Second
)

// clientName is what Nevermind calls itself in initialize.
const clientName = "nevermind"

// ToolResult is one tool call's answer, as untrusted server JSON. IsError is a failed call with the server's text.
type ToolResult struct {
	Content           json.RawMessage `json:"content"`
	StructuredContent json.RawMessage `json:"structuredContent,omitempty"`
	IsError           bool            `json:"isError,omitempty"`
}

// toolSession is one connected server: the MCP client session and, for stdio, its program.
type toolSession interface {
	listTools(ctx context.Context) ([]ToolDefinition, error)
	callTool(ctx context.Context, name string, arguments json.RawMessage) (ToolResult, error)
	close()
	ended() <-chan struct{}
	stderrTail() []byte
}

// newMCPClient returns an SDK client that advertises no capabilities: no sampling, roots or elicitation.
func newMCPClient() *mcp.Client {
	return mcp.NewClient(&mcp.Implementation{Name: clientName, Version: "1"}, &mcp.ClientOptions{Capabilities: &mcp.ClientCapabilities{}})
}

// connectStdio starts the approved program with the plan's env plus its resolved env credentials, and talks to it
// over its standard streams. admit runs right before the program receives its credentials. The port's stdout is
// already line-framed; the SDK's own frame cap is set to the same bound as a second guard.
func connectStdio(ctx context.Context, programs platform.LocalPrograms, plan LaunchPlan, credentials map[Sink]string, admit func() error) (toolSession, error) {
	env := map[string]string{}
	for name, value := range plan.Env {
		env[name] = value
	}
	for sink, value := range credentials {
		if sink.Kind == SinkEnv {
			env[sink.Name] = value
		}
	}
	if err := admit(); err != nil {
		return nil, err
	}
	program, err := programs.Start(ctx, platform.LocalProgramSpec{Identity: *plan.Program, Args: plan.Args, Dir: plan.Dir, Env: env})
	if err != nil {
		return nil, err
	}
	transport := &mcp.IOTransport{Reader: program.Stdout(), Writer: program.Stdin(), MaxLineLength: platform.MaxLocalProgramFrameBytes}
	return connectSession(ctx, transport, program)
}

// connectHTTP talks Streamable HTTP to the plan's exact target through a client bound to it. admit runs before every
// request, so a retired generation sends no credential-bearing request.
func connectHTTP(ctx context.Context, port platform.ToolServerHTTP, plan LaunchPlan, credentials map[Sink]string, admit func() error) (toolSession, error) {
	headers := map[string]string{}
	for name, value := range plan.Headers {
		headers[name] = value
	}
	for sink, value := range credentials {
		if sink.Kind == SinkHeader {
			headers[sink.Name] = value
		}
	}
	client := port.Client(platform.ToolServerBinding{Target: *plan.Target, Headers: headers, Admit: admitRequest(admit)})
	transport := &mcp.StreamableClientTransport{
		Endpoint:     plan.Target.URL,
		HTTPClient:   client,
		MaxEventSize: platform.MaxToolServerEventBytes,
	}
	return connectSession(ctx, transport, nil)
}

// sessionCloseMethod is the HTTP method that ends a Streamable HTTP session.
const sessionCloseMethod = "DELETE"

// admitRequest refuses every request of a retired generation except the DELETE that ends its own session at the
// approved target.
func admitRequest(admit func() error) func(method string) error {
	return func(method string) error {
		if method == sessionCloseMethod {
			return nil
		}
		return admit()
	}
}

func connectSession(ctx context.Context, transport mcp.Transport, program platform.LocalProgram) (toolSession, error) {
	initCtx, cancel := context.WithTimeout(ctx, InitializeTimeout)
	defer cancel()
	session, err := newMCPClient().Connect(initCtx, transport, nil)
	if err != nil {
		if program != nil {
			_ = program.Stop()
		}
		return nil, err
	}
	connected := &sdkToolSession{session: session, program: program, done: make(chan struct{})}
	safego.Go("toolservers.session", connected.waitForEnd)
	return connected, nil
}

type sdkToolSession struct {
	session *mcp.ClientSession
	program platform.LocalProgram
	done    chan struct{}
}

func (s *sdkToolSession) waitForEnd(context.Context) {
	_ = s.session.Wait()
	if s.program != nil {
		_ = s.program.Stop()
	}
	close(s.done)
}

func (s *sdkToolSession) ended() <-chan struct{} { return s.done }

func (s *sdkToolSession) close() { _ = s.session.Close() }

func (s *sdkToolSession) stderrTail() []byte {
	if s.program == nil {
		return nil
	}
	return s.program.StderrTail()
}

func (s *sdkToolSession) listTools(ctx context.Context) ([]ToolDefinition, error) {
	listCtx, cancel := context.WithTimeout(ctx, ListToolsTimeout)
	defer cancel()
	return listToolPages(listCtx, func(ctx context.Context, cursor string) (*mcp.ListToolsResult, error) {
		return s.session.ListTools(ctx, &mcp.ListToolsParams{Cursor: cursor})
	})
}

func (s *sdkToolSession) callTool(ctx context.Context, name string, arguments json.RawMessage) (ToolResult, error) {
	if len(arguments) == 0 {
		arguments = json.RawMessage("{}")
	}
	result, err := s.session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		return ToolResult{}, err
	}
	content, err := json.Marshal(result.Content)
	if err != nil {
		return ToolResult{}, err
	}
	converted := ToolResult{Content: content, IsError: result.IsError}
	if result.StructuredContent != nil {
		converted.StructuredContent, _ = json.Marshal(result.StructuredContent)
	}
	return converted, nil
}

// listToolPages follows tools/list cursors and stops at MaxToolPages pages or MaxToolsPerServer tools, whichever
// comes first, so a server cannot keep discovery going. At the tool cap it keeps the catalog it has and asks for no
// further page.
func listToolPages(ctx context.Context, page func(context.Context, string) (*mcp.ListToolsResult, error)) ([]ToolDefinition, error) {
	var tools []ToolDefinition
	cursor := ""
	for range MaxToolPages {
		result, err := page(ctx, cursor)
		if err != nil {
			return nil, err
		}
		for _, tool := range result.Tools {
			if len(tools) == MaxToolsPerServer {
				return tools, nil
			}
			tools = append(tools, toolDefinitionOf(tool))
		}
		if result.NextCursor == "" || len(tools) == MaxToolsPerServer {
			break
		}
		cursor = result.NextCursor
	}
	return tools, nil
}

func toolDefinitionOf(tool *mcp.Tool) ToolDefinition {
	definition := ToolDefinition{Name: tool.Name, Title: tool.Title, Description: tool.Description}
	if tool.InputSchema != nil {
		definition.InputSchema, _ = json.Marshal(tool.InputSchema)
	}
	if tool.Annotations != nil {
		definition.Annotations, _ = json.Marshal(tool.Annotations)
	}
	definition.Unavailable = inputSchemaUnavailableReason(definition.InputSchema)
	return definition
}
