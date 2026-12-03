package toolservers

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

var tokenSink = Sink{Kind: SinkEnv, Name: "ECHO_TOKEN"}
var tokenReference = Reference{Kind: ReferenceSecret, Name: "token"}

func (h *hostHarness) storeToken(plan LaunchPlan, value string) {
	h.t.Helper()
	if err := StoreCredential(h.keychain, h.ledger, plan, tokenSink, tokenReference, []byte(value)); err != nil {
		h.t.Fatal(err)
	}
}

// TestStartRefusesWithoutAValidLaunchApprovalAndLendsOnlyBoundCredentials: discovery, Test, restarts and calls all
// start through Start, so each of them starts nothing without the approved fingerprint and a bound credential.
func TestStartRefusesWithoutAValidLaunchApprovalAndLendsOnlyBoundCredentials(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	ctx := context.Background()
	if _, err := h.host.Start(ctx, "echo"); !errors.Is(err, ErrNotApproved) {
		t.Fatalf("Start without approval = %v, want ErrNotApproved", err)
	}
	plan := h.approve("echo")
	if _, err := h.host.Start(ctx, "echo"); !errors.Is(err, ErrNeedsBinding) {
		t.Fatalf("Start without a bound credential = %v, want ErrNeedsBinding", err)
	}
	if err := BindCredential(h.ledger, plan, tokenSink, tokenReference); err != nil {
		t.Fatal(err)
	}
	if _, err := h.host.Start(ctx, "echo"); !errors.Is(err, ErrNeedsCredential) {
		t.Fatalf("Start without a stored value = %v, want ErrNeedsCredential", err)
	}
	if len(h.programs.Starts()) != 0 {
		t.Fatal("a refused start launched the program")
	}
	h.storeToken(plan, "t1")
	started, err := h.host.Start(ctx, "echo")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := started.Tool("echo"); !ok {
		t.Fatalf("tools = %+v, want echo", started.Tools)
	}
	starts := h.programs.Starts()
	if len(starts) != 1 || !reflect.DeepEqual(starts[0].Env, map[string]string{"MODE": "test", "ECHO_TOKEN": "t1"}) ||
		!reflect.DeepEqual(starts[0].Args, []string{"--stdio"}) {
		t.Fatalf("starts = %+v, want one start with exactly the plan env and the bound credential", starts)
	}
}

// TestSamePathReplacementBlocksStartUntilTheUserApprovesTheNewProgram: a reinstall at the approved path changes the
// identity, so the fingerprint no longer matches and nothing starts, for a start and a call alike.
func TestSamePathReplacementBlocksStartUntilTheUserApprovesTheNewProgram(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	ctx := context.Background()
	h.storeToken(h.approve("echo"), "t1")
	h.programs.Replace(echoProgram)
	if _, err := h.host.Start(ctx, "echo"); !errors.Is(err, ErrChangedSinceApproval) {
		t.Fatalf("Start after replacement = %v, want ErrChangedSinceApproval", err)
	}
	caller := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	if _, err := h.host.Invoke(ctx, caller, ToolRef{ServerID: "echo", Tool: "echo"}, nil); !errors.Is(err, ErrChangedSinceApproval) {
		t.Fatalf("Invoke after replacement = %v, want ErrChangedSinceApproval", err)
	}
	if len(h.programs.Starts()) != 0 {
		t.Fatal("the replaced program was started")
	}
}

func TestFakePortRefusesAStaleIdentityToo(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	plan := h.plan("echo")
	h.programs.Replace(echoProgram)
	_, err := h.programs.Start(context.Background(), platform.LocalProgramSpec{Identity: *plan.Program})
	if !errors.Is(err, platform.ErrProgramChanged) {
		t.Fatalf("Start of a stale identity = %v, want ErrProgramChanged", err)
	}
}

// TestHandEditRecordsANewApprovalButLendsNoExistingCredential: the edit itself is approved, but the stored token is
// not lent to the changed plan until the user binds it again.
func TestHandEditRecordsANewApprovalButLendsNoExistingCredential(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	ctx := context.Background()
	h.storeToken(h.approve("echo"), "t1")
	if _, err := h.host.Start(ctx, "echo"); err != nil {
		t.Fatal(err)
	}
	h.files.Seed(testConfigPath, []byte(strings.Replace(echoConfig, `"--stdio"`, `"--stdio", "--verbose"`, 1)))
	if _, err := h.host.Start(ctx, "echo"); !errors.Is(err, ErrChangedSinceApproval) {
		t.Fatalf("Start after a hand edit = %v, want ErrChangedSinceApproval until the watcher records it", err)
	}
	edited := h.plan("echo")
	RecordHandEdit(h.ledger, edited)
	if _, err := h.host.Start(ctx, "echo"); !errors.Is(err, ErrNeedsBinding) {
		t.Fatalf("Start after the recorded edit = %v, want ErrNeedsBinding", err)
	}
	if len(h.programs.Starts()) != 1 {
		t.Fatal("the edited plan started without a fresh binding")
	}
	if err := BindCredential(h.ledger, edited, tokenSink, tokenReference); err != nil {
		t.Fatal(err)
	}
	if _, err := h.host.Start(ctx, "echo"); err != nil {
		t.Fatal(err)
	}
	starts := h.programs.Starts()
	if len(starts) != 2 || starts[1].Env["ECHO_TOKEN"] != "t1" || !reflect.DeepEqual(starts[1].Args, []string{"--stdio", "--verbose"}) {
		t.Fatalf("starts = %+v", starts)
	}
}

func TestDisabledAndUnavailableServersNeverStart(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers": {
		"off": {"command": "echo-mcp", "disabled": true},
		"old": {"type": "sse", "url": "https://mcp.example.com/sse"}
	}}`)
	ctx := context.Background()
	if _, err := h.host.Start(ctx, "off"); !errors.Is(err, ErrServerDisabled) {
		t.Fatalf("disabled = %v", err)
	}
	if _, err := h.host.Start(ctx, "old"); !errors.Is(err, ErrServerUnavailable) {
		t.Fatalf("sse = %v", err)
	}
	if _, err := h.host.Start(ctx, "missing"); !errors.Is(err, ErrUnknownServer) {
		t.Fatalf("missing = %v", err)
	}
}

func TestLaunchPlanBindsSinksAndMarksUnpinnedPackagesAsStandingGrants(t *testing.T) {
	cases := map[string]bool{
		"npx -y @modelcontextprotocol/server-github":       true,
		"npx -y @modelcontextprotocol/server-github@2.1.0": false,
		"npx -y server-x@^2":                               true,
		"uvx mcp-server-fetch":                             true,
		"uvx mcp-server-fetch==1.0.0":                      false,
		"pipx run tool":                                    true,
		"bunx tool@latest":                                 true,
		"/usr/local/bin/echo-mcp":                          false,
	}
	for line, want := range cases {
		fields := strings.Fields(line)
		if got := runsUnpinnedPackage(fields[0], fields[1:]); got != want {
			t.Errorf("runsUnpinnedPackage(%q) = %v, want %v", line, got, want)
		}
	}
	h := newHostHarness(t, `{"mcpServers": {"remote": {"type": "streamable-http", "url": "https://MCP.Example.com/mcp",
		"headers": {"Authorization": "Bearer ${secret:api-key}", "X-Team": "core"}}}}`)
	plan := h.plan("remote")
	if plan.Transport != TransportHTTP || plan.Target.URL != "https://mcp.example.com/mcp" || plan.Headers["X-Team"] != "core" {
		t.Fatalf("plan = %+v", plan)
	}
	want := []CredentialSlot{{Sink: Sink{Kind: SinkHeader, Name: "Authorization"}, Template: "Bearer ${secret:api-key}", References: []Reference{{Kind: ReferenceSecret, Name: "api-key"}}}}
	if !reflect.DeepEqual(plan.Credentials, want) {
		t.Fatalf("credentials = %+v", plan.Credentials)
	}
	reserved := ServerConfig{ID: "x", Transport: TransportHTTP, URL: "https://mcp.example.com/mcp", Headers: map[string]string{"Mcp-Session-Id": "s"}}
	if _, err := BuildLaunchPlan(context.Background(), h.programs, reserved); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("reserved header = %v", err)
	}
}
