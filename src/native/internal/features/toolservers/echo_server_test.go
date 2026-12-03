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
	calls      atomic.Int32
	entered    chan string
	release    chan struct{}
	breakOnce  sync.Once
}

func newEchoServer() *echoServer {
	return &echoServer{entered: make(chan string, 16), release: make(chan struct{})}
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
	_ = server.Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(stdin), Writer: nopWriteCloser{stdout}})
}

func (e *echoServer) server(token string, breakConnection func()) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "echo", Version: "1"}, nil)
	objectSchema := map[string]any{"type": "object"}
	server.AddTool(&mcp.Tool{Name: "echo", Description: "Echo the arguments", InputSchema: objectSchema},
		func(_ context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			e.calls.Add(1)
			text, _ := json.Marshal(map[string]any{"arguments": req.Params.Arguments, "token": token})
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(text)}}}, nil
		})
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
