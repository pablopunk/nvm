package toolservers

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
)

// TestARetirementAfterPrepareInstallsNothing: Retire moves the epoch, so a start prepared before it launches nothing.
func TestARetirementAfterPrepareInstallsNothing(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	ctx := context.Background()
	prepared, err := h.host.prepare(ctx, "echo")
	if err != nil {
		t.Fatal(err)
	}
	h.host.Retire("echo")
	if _, err := h.host.launch(ctx, prepared); !errors.Is(err, ErrRetired) {
		t.Fatalf("launch after Retire = %v, want ErrRetired", err)
	}
	if len(h.programs.Starts()) != 0 {
		t.Fatal("a retired start launched the program")
	}
}

// TestRetiringDuringStartupCancelsItAndCountsNoFailure: the startup is cancelled, the start reports ErrRetired, and
// the obsolete generation's failure does not hold back the next start.
func TestRetiringDuringStartupCancelsItAndCountsNoFailure(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers": {"mute": {"command": "mute-mcp"}}}`)
	entered := make(chan struct{})
	h.programs.Install("/usr/local/bin/mute-mcp", func(ctx context.Context, stdin io.Reader, _ io.Writer, _ io.Writer, _ map[string]string) {
		close(entered)
		_, _ = io.Copy(io.Discard, stdin)
	})
	h.approve("mute")
	result := make(chan error, 1)
	go func() {
		_, err := h.host.Start(context.Background(), "mute")
		result <- err
	}()
	<-entered
	h.host.Retire("mute")
	if err := <-result; !errors.Is(err, ErrRetired) {
		t.Fatalf("Start during retirement = %v, want ErrRetired", err)
	}
	h.host.mu.Lock()
	defer h.host.mu.Unlock()
	for id, record := range h.host.restarts {
		if len(record.failures) != 0 {
			t.Fatalf("the retired startup counted as a failure under %q: %+v", id, record)
		}
	}
}

// TestNeverPromptingCallersAreRefusedBeforeAnythingStarts: the policy runs before the start, so a background run
// without a grant never launches the server or lends it a credential.
func TestNeverPromptingCallersAreRefusedBeforeAnythingStarts(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	for _, caller := range []Caller{{Kind: CallerBackground, ID: "job-1"}, {Kind: CallerExtension, ID: "acme.tools", PrivateData: true}} {
		if _, err := h.host.Invoke(context.Background(), caller, ToolRef{ServerID: "echo", Tool: "echo"}, nil); !errors.Is(err, ErrCallRefused) {
			t.Fatalf("%s = %v, want ErrCallRefused", caller.Kind, err)
		}
	}
	if len(h.programs.Starts()) != 0 {
		t.Fatal("a refused caller started the server")
	}
}

// TestAQueuedCallIsCheckedAgainstGrantsWhenItGetsASlot: a grant revoked while the call waited for a slot refuses it
// before it reaches the server.
func TestAQueuedCallIsCheckedAgainstGrantsWhenItGetsASlot(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	started, err := h.host.Start(context.Background(), "echo")
	if err != nil {
		t.Fatal(err)
	}
	gen := started.generation
	for range MaxCallsInFlight {
		gen.slots <- struct{}{}
	}
	var revoked atomic.Bool
	result := make(chan error, 1)
	go func() {
		_, err := gen.call(context.Background(), "echo", nil, func() error {
			if revoked.Load() {
				return ErrCallRefused
			}
			return nil
		})
		result <- err
	}()
	revoked.Store(true)
	<-gen.slots
	if err := <-result; !errors.Is(err, ErrCallRefused) || h.echo.calls.Load() != 0 {
		t.Fatalf("queued call = %v after %d server calls; want refused before the server", err, h.echo.calls.Load())
	}
}

// TestRotatingACredentialStartsAFreshSessionAndDropsGrants: a new value gets a new binding revision, which is part of
// both the generation and the grant identity.
func TestRotatingACredentialStartsAFreshSessionAndDropsGrants(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	ctx := context.Background()
	background := Caller{Kind: CallerBackground, ID: "job-1"}
	started, err := h.host.Start(ctx, "echo")
	if err != nil {
		t.Fatal(err)
	}
	tool, _ := started.Tool("echo")
	addGrant(h.ledger, grantContext{serverID: "echo", tool: tool, launchFingerprint: started.LaunchFingerprint, bindingsFingerprint: started.BindingsFingerprint}, background, GrantAlways)
	if _, err := h.host.Invoke(ctx, background, ToolRef{ServerID: "echo", Tool: "echo"}, nil); err != nil {
		t.Fatal(err)
	}
	h.storeToken(h.plan("echo"), "t2")
	if _, err := h.host.Invoke(ctx, background, ToolRef{ServerID: "echo", Tool: "echo"}, nil); !errors.Is(err, ErrCallRefused) {
		t.Fatalf("background call after rotation = %v, want the old grant dropped", err)
	}
	if _, err := h.host.Start(ctx, "echo"); err != nil {
		t.Fatal(err)
	}
	starts := h.programs.Starts()
	if len(starts) != 2 || starts[1].Env["ECHO_TOKEN"] != "t2" {
		t.Fatalf("starts = %+v, want a fresh session with the rotated value", starts)
	}
}

func TestATimeoutChangeStartsANewGeneration(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	ctx := context.Background()
	if _, err := h.host.Start(ctx, "echo"); err != nil {
		t.Fatal(err)
	}
	h.files.Seed(testConfigPath, []byte(strings.Replace(echoConfig, `"args": ["--stdio"],`, `"args": ["--stdio"], "timeout": 5,`, 1)))
	if _, err := h.host.Start(ctx, "echo"); err != nil {
		t.Fatal(err)
	}
	if starts := len(h.programs.Starts()); starts != 2 {
		t.Fatalf("starts = %d, want a new generation for the new timeout", starts)
	}
	huge := 1e300
	if got := callTimeout(&huge); got != MaxCallTimeout {
		t.Fatalf("callTimeout(1e300) = %v, want the clamp", got)
	}
}

func TestARetiredGenerationMayOnlyCloseItsSession(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	started, err := h.host.Start(context.Background(), "echo")
	if err != nil {
		t.Fatal(err)
	}
	gen := started.generation
	admit := func(method string) error {
		_, err := gen.admitRequest(method)
		return err
	}
	if admit("POST") != nil || admit("GET") != nil {
		t.Fatal("a live generation was refused")
	}
	inFlight, _ := gen.admitRequest("GET")
	h.host.Retire("echo")
	if !errors.Is(admit("POST"), ErrRetired) || !errors.Is(admit("GET"), ErrRetired) || admit("DELETE") != nil {
		t.Fatal("a retired generation may send only the session DELETE")
	}
	select {
	case <-inFlight.Abort:
	default:
		t.Fatal("retiring did not end a request admitted before it")
	}
}
