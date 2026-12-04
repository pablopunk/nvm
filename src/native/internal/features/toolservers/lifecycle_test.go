package toolservers

import (
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func (h *hostHarness) readyEcho() {
	h.t.Helper()
	h.storeToken(h.approve("echo"), "t1")
}

// waitForSessionEnd waits until the generation's session has ended and the host has recorded it.
func (h *hostHarness) waitForSessionEnd(gen *generation) {
	h.t.Helper()
	h.host.mu.Lock()
	session := gen.session
	h.host.mu.Unlock()
	<-session.ended()
}

func TestConcurrentFirstCallsShareOneStartup(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := h.host.Start(context.Background(), "echo")
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if starts := len(h.programs.Starts()); starts != 1 {
		t.Fatalf("program started %d times, want one shared startup", starts)
	}
}

func TestRetireCancelsInFlightCallsAndDropsTheirLateResults(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	asker := &allowAll{}
	h.host.deps.Asker = asker
	caller := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	result := make(chan error, 1)
	go func() {
		_, err := h.host.Invoke(context.Background(), caller, ToolRef{ServerID: "echo", Tool: "block"}, nil)
		result <- err
	}()
	<-h.echo.entered
	h.host.Retire("echo")
	if err := <-result; !errors.Is(err, ErrRetired) {
		t.Fatalf("call during retire = %v, want ErrRetired", err)
	}
	close(h.echo.release)
}

// TestUnknownOutcomesAreReportedAndNeverReplayed: the connection breaks after the server received the call. The call
// reports an unknown outcome, the tool ran once, and the next call waits out the restart backoff instead of
// replaying anything.
func TestUnknownOutcomesAreReportedAndNeverReplayed(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	h.host.deps.Asker = &allowAll{}
	ctx := context.Background()
	caller := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	started, err := h.host.Start(ctx, "echo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.host.Invoke(ctx, caller, ToolRef{ServerID: "echo", Tool: "break"}, nil); !errors.Is(err, ErrOutcomeUnknown) {
		t.Fatalf("broken call = %v, want ErrOutcomeUnknown", err)
	}
	h.waitForSessionEnd(started.generation)
	if _, err := h.host.Invoke(ctx, caller, ToolRef{ServerID: "echo", Tool: "echo"}, nil); !errors.Is(err, ErrRestartBackoff) {
		t.Fatalf("call right after the crash = %v, want ErrRestartBackoff", err)
	}
	if calls, starts := h.echo.calls.Load(), len(h.programs.Starts()); calls != 1 || starts != 1 {
		t.Fatalf("tool ran %d times over %d starts; want one each, with no replay", calls, starts)
	}
	h.advance(2 * time.Second)
	result, err := h.host.Invoke(ctx, caller, ToolRef{ServerID: "echo", Tool: "echo"}, []byte(`{"n":1}`))
	if err != nil || !strings.Contains(string(result.Content), `\"token\":\"[redacted]\"`) {
		t.Fatalf("call after backoff = %s, %v", result.Content, err)
	}
	if starts := len(h.programs.Starts()); starts != 2 {
		t.Fatalf("starts = %d, want a lazy restart", starts)
	}
}

func TestRepeatedStartFailuresMarkTheServerFailedUntilReset(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers": {"broken": {"command": "broken-mcp"}}}`)
	h.programs.Install("/usr/local/bin/broken-mcp", func(context.Context, io.Reader, io.Writer, io.Writer, map[string]string) {})
	h.approve("broken")
	ctx := context.Background()
	steps := []struct {
		advance time.Duration
		want    error
	}{
		{0, nil}, {0, ErrRestartBackoff}, {time.Second, nil}, {0, ErrRestartBackoff}, {4 * time.Second, nil},
		{time.Hour, ErrServerFailed},
	}
	for i, step := range steps {
		h.advance(step.advance)
		_, err := h.host.Start(ctx, "broken")
		if err == nil {
			t.Fatalf("step %d: a broken server started", i)
		}
		if step.want != nil && !errors.Is(err, step.want) {
			t.Fatalf("step %d: %v, want %v", i, err, step.want)
		}
		if step.want == nil && (errors.Is(err, ErrRestartBackoff) || errors.Is(err, ErrServerFailed)) {
			t.Fatalf("step %d: %v, want a real start attempt", i, err)
		}
	}
	h.host.ResetFailures("broken")
	if _, err := h.host.Start(ctx, "broken"); errors.Is(err, ErrServerFailed) || errors.Is(err, ErrRestartBackoff) {
		t.Fatalf("after reset = %v, want a new attempt", err)
	}
	if starts := len(h.programs.Starts()); starts != 4 {
		t.Fatalf("starts = %d, want 4 real attempts", starts)
	}
}

// TestOversizedFrameFailsStartupBeforeDecoding: the port cuts a frame at 4 MiB, so the client never decodes it.
func TestOversizedFrameFailsStartupBeforeDecoding(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers": {"flood": {"command": "flood-mcp"}}}`)
	h.programs.Install("/usr/local/bin/flood-mcp", func(_ context.Context, stdin io.Reader, stdout io.Writer, _ io.Writer, _ map[string]string) {
		go func() { _, _ = io.Copy(io.Discard, stdin) }()
		_, _ = io.WriteString(stdout, `{"jsonrpc":"2.0","id":1,"result":"`+strings.Repeat("x", 5<<20)+"\"}\n")
	})
	h.approve("flood")
	if _, err := h.host.Start(context.Background(), "flood"); err == nil {
		t.Fatal("a server that sent a 5 MiB frame started")
	}
}

func TestToolDiscoveryStopsAt512Tools(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.echo.extraTools = 600
	h.readyEcho()
	started, err := h.host.Start(context.Background(), "echo")
	if err != nil {
		t.Fatal(err)
	}
	if len(started.Tools) != MaxToolsPerServer {
		t.Fatalf("listed %d tools, want the %d cap", len(started.Tools), MaxToolsPerServer)
	}
}

func TestToolPagesStopAtTenPages(t *testing.T) {
	pages := 0
	endless := func(_ context.Context, cursor string) (*mcp.ListToolsResult, error) {
		pages++
		tools := make([]*mcp.Tool, 10)
		for i := range tools {
			tools[i] = &mcp.Tool{Name: "t" + strconv.Itoa(pages) + "-" + strconv.Itoa(i)}
		}
		return &mcp.ListToolsResult{Tools: tools, NextCursor: "page-" + strconv.Itoa(pages)}, nil
	}
	tools, err := listToolPages(context.Background(), endless)
	if err != nil || pages != MaxToolPages || len(tools) != 100 {
		t.Fatalf("pages = %d, tools = %d, err = %v; want %d pages", pages, len(tools), err, MaxToolPages)
	}
}

func TestToolPagesStopAtExactly512ToolsWithoutAnotherRequest(t *testing.T) {
	pages := 0
	full := func(_ context.Context, _ string) (*mcp.ListToolsResult, error) {
		pages++
		tools := make([]*mcp.Tool, MaxToolsPerServer)
		for i := range tools {
			tools[i] = &mcp.Tool{Name: "t" + strconv.Itoa(i)}
		}
		return &mcp.ListToolsResult{Tools: tools, NextCursor: "more"}, nil
	}
	tools, err := listToolPages(context.Background(), full)
	if err != nil || pages != 1 || len(tools) != MaxToolsPerServer {
		t.Fatalf("pages = %d, tools = %d, err = %v; want one page of %d", pages, len(tools), err, MaxToolsPerServer)
	}
}
