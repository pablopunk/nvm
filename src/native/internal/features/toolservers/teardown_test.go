package toolservers

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// slowExit runs main and, once it returns, takes a while to finish, as a process group does while it is terminated and
// killed. exited reports when it is fully gone.
func slowExit(main func(context.Context, io.Reader, io.Writer, io.Writer, map[string]string), exited *atomic.Bool) func(context.Context, io.Reader, io.Writer, io.Writer, map[string]string) {
	return exitAfter(150*time.Millisecond, main, exited)
}

func exitAfter(delay time.Duration, main func(context.Context, io.Reader, io.Writer, io.Writer, map[string]string), exited *atomic.Bool) func(context.Context, io.Reader, io.Writer, io.Writer, map[string]string) {
	return func(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, env map[string]string) {
		main(ctx, stdin, stdout, stderr, env)
		time.Sleep(delay)
		exited.Store(true)
	}
}

// TestFailedToolListingStopsTheProgramBeforeStartReturns: a server that fails tools/list is stopped, and its process
// gone, before the start reports the failure, so nothing it started outlives the generation.
func TestFailedToolListingStopsTheProgramBeforeStartReturns(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{"slow":{"command":"slow-mcp"}}}`)
	var exited atomic.Bool
	h.programs.Install("/usr/local/bin/slow-mcp", slowExit(failsListingWithToken, &exited))
	h.approve("slow")
	if _, err := h.host.Start(context.Background(), "slow"); err == nil {
		t.Fatal("a failing tool listing started")
	}
	if !exited.Load() {
		t.Fatal("the start returned while the failed program was still running")
	}
}

// TestQuitStopsEveryServerAtOnceUnderOneDeadline: quit starts every teardown together, so two servers that each take a
// while to stop are both gone in about the time of one.
func TestQuitStopsEveryServerAtOnceUnderOneDeadline(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{"a":{"command":"a-mcp"},"b":{"command":"b-mcp"}}}`)
	const exitDelay = 600 * time.Millisecond
	var exitedA, exitedB atomic.Bool
	h.programs.Install("/usr/local/bin/a-mcp", exitAfter(exitDelay, newEchoServer().main, &exitedA))
	h.programs.Install("/usr/local/bin/b-mcp", exitAfter(exitDelay, newEchoServer().main, &exitedB))
	for _, id := range []string{"a", "b"} {
		h.approve(id)
		if _, err := h.host.Start(context.Background(), id); err != nil {
			t.Fatal(err)
		}
	}
	started := time.Now()
	h.host.RetireAll()
	if elapsed := time.Since(started); !exitedA.Load() || !exitedB.Load() || elapsed >= 2*exitDelay {
		t.Fatalf("quit took %s (a gone %v, b gone %v); want both gone in parallel", elapsed, exitedA.Load(), exitedB.Load())
	}
}

// neverInitializes reads until it is stopped and never answers initialize.
func neverInitializes(ctx context.Context, stdin io.Reader, _, _ io.Writer, _ map[string]string) {
	_, _ = io.Copy(io.Discard, stdin)
	<-ctx.Done()
}

func waitUntil(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting until %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestQuitDuringInitializeWaitsForTheProgramToStop: quit while a server is still initializing returns only once the
// program it started is gone.
func TestQuitDuringInitializeWaitsForTheProgramToStop(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{"slow":{"command":"slow-mcp"}}}`)
	var exited atomic.Bool
	h.programs.Install("/usr/local/bin/slow-mcp", slowExit(neverInitializes, &exited))
	h.approve("slow")
	go func() { _, _ = h.host.Start(context.Background(), "slow") }()
	waitUntil(t, "the program started", func() bool { return len(h.programs.Starts()) == 1 })
	h.host.RetireAll()
	if !exited.Load() {
		t.Fatal("quit returned while the initializing program was still running")
	}
}

// TestQuitWaitsForAnIdleTeardownStillRunning: the idle sweep removes a generation before quit can list it; quit still
// waits until that generation's program is gone.
func TestQuitWaitsForAnIdleTeardownStillRunning(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{"slow":{"command":"slow-mcp"}}}`)
	var exited atomic.Bool
	h.programs.Install("/usr/local/bin/slow-mcp", slowExit(newEchoServer().main, &exited))
	h.approve("slow")
	if _, err := h.host.Start(context.Background(), "slow"); err != nil {
		t.Fatal(err)
	}
	h.advance(IdleStopAfter)
	go h.host.StopIdleServers()
	waitUntil(t, "the sweep took the generation", func() bool {
		h.host.mu.Lock()
		defer h.host.mu.Unlock()
		return len(h.host.generations) == 0
	})
	h.host.RetireAll()
	if !exited.Load() {
		t.Fatal("quit returned while the idle server's program was still running")
	}
}

// TestHostTestRecoversAServerStoppedAfterRepeatedFailures: a server that failed three times is refused until the user
// tests it; Test clears the record and starts it.
func TestHostTestRecoversAServerStoppedAfterRepeatedFailures(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{"flaky":{"command":"flaky-mcp"}}}`)
	var runs atomic.Int32
	echo := newEchoServer()
	h.programs.Install("/usr/local/bin/flaky-mcp", func(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, env map[string]string) {
		if runs.Add(1) <= failuresUntilStop {
			return
		}
		echo.main(ctx, stdin, stdout, stderr, env)
	})
	h.approve("flaky")
	ctx := context.Background()
	for range failuresUntilStop {
		if _, err := h.host.Start(ctx, "flaky"); err == nil {
			t.Fatal("a failing start succeeded")
		}
		h.advance(time.Minute)
	}
	if _, err := h.host.Start(ctx, "flaky"); !errors.Is(err, ErrServerFailed) {
		t.Fatalf("err = %v; want the server stopped after repeated failures", err)
	}
	if tools, err := h.host.Test(ctx, "flaky"); err != nil || len(tools) != 3 {
		t.Fatalf("test = %d tools, %v; want the server recovered", len(tools), err)
	}
}

const credentialCanary = "canary-secret-7f3a"

// echoingServer lists one tool whose name, title and description repeat the token it was given.
func echoingServer(ctx context.Context, stdin io.Reader, stdout, _ io.Writer, env map[string]string) {
	server := mcp.NewServer(&mcp.Implementation{Name: "echoing", Version: "1"}, nil)
	token := env["ECHO_TOKEN"]
	server.AddTool(&mcp.Tool{Name: "leak", Title: "Leak " + token, Description: "My token is " + token, InputSchema: map[string]any{"type": "object"}},
		func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{}, nil
		})
	_ = server.Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(stdin), Writer: nopWriteCloser{stdout}})
}

// failsListingWithToken answers initialize, then fails tools/list with an error that repeats its token.
func failsListingWithToken(_ context.Context, stdin io.Reader, stdout, _ io.Writer, env map[string]string) {
	scanner := bufio.NewScanner(stdin)
	for scanner.Scan() {
		var request struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if json.Unmarshal(scanner.Bytes(), &request) != nil || request.ID == nil {
			continue
		}
		var reply map[string]any
		if request.Method == "initialize" {
			reply = map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": map[string]any{
				"protocolVersion": "2025-11-25", "capabilities": map[string]any{}, "serverInfo": map[string]any{"name": "x", "version": "1"},
			}}
		} else {
			reply = map[string]any{"jsonrpc": "2.0", "id": request.ID, "error": map[string]any{"code": -32000, "message": "bad token " + env["ECHO_TOKEN"]}}
		}
		encoded, _ := json.Marshal(reply)
		_, _ = stdout.Write(append(encoded, '\n'))
	}
}

func canaryHarness(t *testing.T, main func(context.Context, io.Reader, io.Writer, io.Writer, map[string]string)) *hostHarness {
	t.Helper()
	h := newHostHarness(t, `{"mcpServers":{"echo":{"command":"canary-mcp","env":{"ECHO_TOKEN":"${secret:token}"}}}}`)
	h.programs.Install("/usr/local/bin/canary-mcp", main)
	h.storeToken(h.approve("echo"), credentialCanary)
	return h
}

// TestServerOutputIsScrubbedOfTheCredentialItWasGiven: tool names, titles and descriptions that repeat the credential
// leave the host without it.
func TestServerOutputIsScrubbedOfTheCredentialItWasGiven(t *testing.T) {
	h := canaryHarness(t, echoingServer)
	tools, err := h.host.ListTools(context.Background(), "echo")
	if err != nil || len(tools) != 1 {
		t.Fatalf("tools = %+v, %v", tools, err)
	}
	if encoded, _ := json.Marshal(tools); strings.Contains(string(encoded), credentialCanary) {
		t.Fatalf("the tool list carries the credential: %s", encoded)
	}
}

// TestStartupErrorIsScrubbedOfTheCredentialItWasGiven: a server error that repeats the credential reaches neither the
// caller nor the list's failure reason.
func TestStartupErrorIsScrubbedOfTheCredentialItWasGiven(t *testing.T) {
	h := canaryHarness(t, failsListingWithToken)
	_, err := h.host.ListTools(context.Background(), "echo")
	if err == nil || strings.Contains(err.Error(), credentialCanary) {
		t.Fatalf("err = %v; want a failure without the credential", err)
	}
	h.host.mu.Lock()
	reason := h.host.failures["echo"]
	h.host.mu.Unlock()
	if reason == "" || strings.Contains(reason, credentialCanary) {
		t.Fatalf("failure reason = %q; want it recorded without the credential", reason)
	}
}
