package toolservers

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

// TestTheLaunchGateOrdersProcessCreationAgainstRetirement: the host admits a launch only for its current, starting
// generation; a retirement that arrives while a launch is admitted waits until the process exists; and after
// RetireAll the shared gate refuses every launch and install.
func TestTheLaunchGateOrdersProcessCreationAgainstRetirement(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	ctx := context.Background()
	prepared, err := h.host.prepare(ctx, "echo")
	if err != nil {
		t.Fatal(err)
	}
	gen, created, teardown, err := h.host.installGeneration(ctx, prepared)
	teardown()
	if err != nil || !created {
		t.Fatalf("install = %v, created %v", err, created)
	}
	release, err := gen.Enter()
	if err != nil {
		t.Fatal(err)
	}
	retired := make(chan struct{})
	go func() {
		h.host.Retire("echo")
		close(retired)
	}()
	select {
	case <-retired:
		t.Fatal("the retirement did not wait for the admitted launch")
	case <-time.After(50 * time.Millisecond):
	}
	release()
	<-retired
	if _, err := gen.Enter(); !errors.Is(err, ErrRetired) {
		t.Fatalf("Enter after retirement = %v, want ErrRetired", err)
	}
	h.host.recordStartup(gen, nil, nil, ErrRetired)
	h.host.RetireAll()
	again, err := h.host.prepare(ctx, "echo")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, teardown, err := h.host.installGeneration(ctx, again); !errors.Is(err, ErrRetired) {
		teardown()
		t.Fatalf("install after RetireAll = %v, want ErrRetired", err)
	}
}

// TestAServerThatChoosesTheSDKDrivenProtocolIsRefused: the host asks for 2025-11-25; a server that settles on a
// version where the SDK lists and retries calls by itself does not start.
func TestAServerThatChoosesTheSDKDrivenProtocolIsRefused(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers": {"newer": {"command": "newer-mcp"}}}`)
	h.programs.Install("/usr/local/bin/newer-mcp", answerInitializeWith("2026-07-28"))
	h.approve("newer")
	if _, err := h.host.Start(context.Background(), "newer"); !errors.Is(err, ErrProtocolVersion) {
		t.Fatalf("Start = %v, want ErrProtocolVersion", err)
	}
	h.files.Seed(testConfigPath, []byte(echoConfig))
	h.readyEcho()
	started, err := h.host.Start(context.Background(), "echo")
	if err != nil {
		t.Fatal(err)
	}
	session := started.generation.session.(*sdkToolSession).session
	if version := session.InitializeResult().ProtocolVersion; version != pinnedProtocolVersion {
		t.Fatalf("negotiated %q, want the pinned %q", version, pinnedProtocolVersion)
	}
}

// answerInitializeWith is a raw stdio server that answers initialize with a chosen protocol version.
func answerInitializeWith(version string) func(context.Context, io.Reader, io.Writer, io.Writer, map[string]string) {
	return func(_ context.Context, stdin io.Reader, stdout io.Writer, _ io.Writer, _ map[string]string) {
		lines := bufio.NewScanner(stdin)
		for lines.Scan() {
			var request struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
			}
			if json.Unmarshal(lines.Bytes(), &request) != nil || request.Method != "initialize" {
				continue
			}
			result := `{"protocolVersion":"` + version + `","capabilities":{"tools":{}},"serverInfo":{"name":"newer","version":"1"}}`
			_, _ = io.WriteString(stdout, `{"jsonrpc":"2.0","id":`+string(request.ID)+`,"result":`+result+"}\n")
		}
	}
}

// TestRotationIsOneSnapshotAndRetiresTheOldGeneration: a call admitted before a rotation is refused when it reaches
// its slot, a value replaced behind a binding's back is never lent, and RotateCredential retires the old session.
func TestRotationIsOneSnapshotAndRetiresTheOldGeneration(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	ctx := context.Background()
	started, err := h.host.Start(ctx, "echo")
	if err != nil {
		t.Fatal(err)
	}
	plan := h.plan("echo")
	if err := StoreCredential(h.keychain, h.ledger, plan, tokenSink, tokenReference, []byte("t2")); err != nil {
		t.Fatal(err)
	}
	if err := h.host.checkLiveIdentity(started); !errors.Is(err, ErrCredentialChanged) {
		t.Fatalf("a call admitted before the rotation = %v, want ErrCredentialChanged", err)
	}
	if _, err := publishCredentialItem(h.keychain, keychainAccount("echo", tokenReference), []byte("swapped")); err != nil {
		t.Fatal(err)
	}
	h.host.Retire("echo")
	if _, err := h.host.Start(ctx, "echo"); !errors.Is(err, ErrCredentialChanged) {
		t.Fatalf("start with a value the binding was not made for = %v, want ErrCredentialChanged", err)
	}
	if err := h.host.RotateCredential(plan, tokenSink, tokenReference, []byte("t3")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.host.Start(ctx, "echo"); err != nil {
		t.Fatal(err)
	}
	if err := h.host.RotateCredential(plan, tokenSink, tokenReference, []byte("t4")); err != nil {
		t.Fatal(err)
	}
	h.host.mu.Lock()
	running := len(h.host.generations)
	h.host.mu.Unlock()
	if running != 0 {
		t.Fatal("RotateCredential left the old generation running")
	}
	for _, start := range h.programs.Starts() {
		if strings.Contains(start.Env["ECHO_TOKEN"], "swapped") {
			t.Fatal("a value no binding was made for was lent")
		}
	}
}

// TestRestartRecordsBelongToOneGenerationIdentity: a server that failed under one plan starts fresh after an edit.
func TestRestartRecordsBelongToOneGenerationIdentity(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers": {"broken": {"command": "broken-mcp"}}}`)
	h.programs.Install("/usr/local/bin/broken-mcp", func(context.Context, io.Reader, io.Writer, io.Writer, map[string]string) {})
	h.approve("broken")
	ctx := context.Background()
	for _, advance := range []time.Duration{0, time.Second, 4 * time.Second} {
		h.advance(advance)
		_, _ = h.host.Start(ctx, "broken")
	}
	if _, err := h.host.Start(ctx, "broken"); !errors.Is(err, ErrServerFailed) {
		t.Fatalf("after three failures = %v, want ErrServerFailed", err)
	}
	h.files.Seed(testConfigPath, []byte(`{"mcpServers": {"broken": {"command": "broken-mcp", "args": ["--fixed"]}}}`))
	RecordHandEdit(h.ledger, h.plan("broken"))
	if _, err := h.host.Start(ctx, "broken"); errors.Is(err, ErrServerFailed) || errors.Is(err, ErrRestartBackoff) {
		t.Fatalf("the edited server inherited the old failures: %v", err)
	}
}
