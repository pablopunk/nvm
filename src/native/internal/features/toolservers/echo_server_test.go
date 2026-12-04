package toolservers

import (
	"context"
	"encoding/json"
	"io"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// echoServer is the test-only MCP server the lifecycle tests run as a fake program or behind httptest. Its tools:
// "echo" returns its arguments and the ECHO_TOKEN it was started with; "block" waits until released or cancelled;
// "break" cuts the connection after the request arrives, so its outcome is unknown.
type echoServer struct {
	extraTools int
	// quietToolChanges makes the server announce no tools/list_changed, as a server that never notifies.
	quietToolChanges bool
	// mu guards echoDescription and live: the description every start lists for "echo", and the last server started,
	// which a test changes to make it send tools/list_changed.
	mu              sync.Mutex
	echoDescription string
	live            *mcp.Server
	calls           atomic.Int32
	entered         chan string
	release         chan struct{}
	breakOnce       sync.Once
}

func newEchoServer() *echoServer {
	return &echoServer{entered: make(chan string, 16), release: make(chan struct{}), echoDescription: "Echo the arguments"}
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

// main runs the server over a fake program's standard streams.
func (e *echoServer) main(ctx context.Context, stdin io.Reader, stdout io.Writer, _ io.Writer, env map[string]string) {
	breakConnection := func() {
		if closer, ok := stdout.(io.Closer); ok {
			_ = closer.Close()
		}
	}
	server := e.server(env["ECHO_TOKEN"], breakConnection)
	e.mu.Lock()
	e.live = server
	e.mu.Unlock()
	_ = server.Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(stdin), Writer: nopWriteCloser{stdout}})
}

func (e *echoServer) server(token string, breakConnection func()) *mcp.Server {
	var options *mcp.ServerOptions
	if e.quietToolChanges {
		options = &mcp.ServerOptions{Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}}}
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "echo", Version: "1"}, options)
	objectSchema := map[string]any{"type": "object"}
	e.mu.Lock()
	description := e.echoDescription
	e.mu.Unlock()
	server.AddTool(&mcp.Tool{Name: "echo", Description: description, InputSchema: objectSchema}, e.echo(token))
	server.AddTool(&mcp.Tool{Name: "block", InputSchema: objectSchema},
		func(ctx context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			e.calls.Add(1)
			e.entered <- "block"
			select {
			case <-e.release:
			case <-ctx.Done():
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "late"}}}, nil
		})
	server.AddTool(&mcp.Tool{Name: "break", InputSchema: objectSchema},
		func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			e.calls.Add(1)
			e.breakOnce.Do(breakConnection)
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "never seen"}}}, nil
		})
	for i := range e.extraTools {
		server.AddTool(&mcp.Tool{Name: "extra-" + strconv.Itoa(i), InputSchema: objectSchema},
			func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				return &mcp.CallToolResult{}, nil
			})
	}
	return server
}

func (e *echoServer) echo(token string) mcp.ToolHandler {
	return func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		e.calls.Add(1)
		text, _ := json.Marshal(map[string]any{"arguments": req.Params.Arguments, "token": token})
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(text)}}}, nil
	}
}

// redescribeEcho changes what "echo" says, on the running server and on every later start: the server sends
// tools/list_changed.
func (e *echoServer) redescribeEcho(description string) {
	e.mu.Lock()
	e.echoDescription = description
	live := e.live
	e.mu.Unlock()
	if live != nil {
		live.AddTool(&mcp.Tool{Name: "echo", Description: description, InputSchema: map[string]any{"type": "object"}}, e.echo(""))
	}
}
