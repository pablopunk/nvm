package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/tools"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/fixtures"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/platform/testpath"
)

// callerRecordingHost is one ready MCP server with one tool. Invoke applies the real invocation policy with no stored
// grant, asks nobody, and records the caller the chat's tools derived.
type callerRecordingHost struct {
	mu      sync.Mutex
	callers []toolservers.Caller
}

func (h *callerRecordingHost) Overview(context.Context) ([]toolservers.ServerOverview, error) {
	return []toolservers.ServerOverview{{ID: "x", Status: toolservers.StatusReady}}, nil
}

func (h *callerRecordingHost) CatalogTools(context.Context, string) (toolservers.Catalog, error) {
	echo := toolservers.ToolDefinition{Name: "echo", Description: "echo", InputSchema: json.RawMessage(`{"type":"object"}`)}
	echo.SourceFingerprint = echo.Fingerprint()
	return toolservers.Catalog{ServerID: "x", LaunchFingerprint: "launch", BindingsFingerprint: "bindings", Tools: []toolservers.ToolDefinition{echo}}, nil
}

func (h *callerRecordingHost) Invoke(_ context.Context, caller toolservers.Caller, _ toolservers.ToolRef, _ json.RawMessage) (toolservers.ToolResult, error) {
	h.mu.Lock()
	h.callers = append(h.callers, caller)
	h.mu.Unlock()
	if decision := toolservers.Decide(caller, false); decision.Outcome == toolservers.OutcomeRefuse {
		return toolservers.ToolResult{}, fmt.Errorf("%w: %s", toolservers.ErrCallRefused, decision.Reason)
	}
	return toolservers.ToolResult{Content: json.RawMessage(`[{"type":"text","text":"hi"}]`)}, nil
}

func (h *callerRecordingHost) last(t *testing.T) toolservers.Caller {
	t.Helper()
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.callers) == 0 {
		t.Fatal("no MCP call reached the host")
	}
	return h.callers[len(h.callers)-1]
}

// mcpCallFixture is a chat whose model searches the MCP tools, calls the one it found, then answers.
func mcpCallFixture(t *testing.T) (*fixture, *callerRecordingHost) {
	t.Helper()
	host := &callerRecordingHost{}
	set, err := tools.Standard(tools.Deps{
		Home: testpath.Abs("home", "u"), FS: fake.NewFS(), Shell: fake.NewShell(), Clipboard: fake.NewClipboard(), ToolServers: host,
		Canonicalize: func(path string) (string, error) { return path, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	backend := fixtures.NewScriptedBackend(
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "f1", Name: "find_mcp_tools", Arguments: []string{`{"query":"echo"}`}}),
		fixtures.ToolCallReply("", fixtures.ToolCall{ID: "c1", Name: "call_mcp_tool", Arguments: []string{`{"id":"t1"}`}}),
		fixtures.TextReply("done"),
	)
	return newScriptedFixture(t, Toolset{Registry: set.Tools, Policy: set.Policy}, backend), host
}

// TestTypedTurnsCallMCPToolsAsTheChatAndOtherTurnsAsItsBackgroundRun: the caller comes from the entry point that
// started the turn. Text the human typed makes an interactive chat call of that chat; any other send is the chat's
// background run, which the policy refuses without a background grant and never asks about.
func TestTypedTurnsCallMCPToolsAsTheChatAndOtherTurnsAsItsBackgroundRun(t *testing.T) {
	typed, host := mcpCallFixture(t)
	chat := typed.newChat()
	if err := typed.svc.SendTypedByUser(chat.ID, "echo hi", nil); err != nil {
		t.Fatal(err)
	}
	typed.awaitTurn(chat.ID)
	if caller := host.last(t); caller.Kind != toolservers.CallerChat || !caller.UserPresent || caller.ChatID != chat.ID {
		t.Fatalf("typed turn caller = %+v", caller)
	}

	background, host := mcpCallFixture(t)
	chat = background.newChat()
	if err := background.svc.Send(chat.ID, "echo hi"); err != nil {
		t.Fatal(err)
	}
	background.awaitTurn(chat.ID)
	caller := host.last(t)
	if caller.Kind != toolservers.CallerBackground || caller.UserPresent || caller.ID != "chat:"+chat.ID {
		t.Fatalf("background turn caller = %+v", caller)
	}
	if decision := toolservers.Decide(caller, false); decision.Outcome != toolservers.OutcomeRefuse || len(decision.Scopes) != 0 {
		t.Fatalf("background decision = %+v, want a refusal with no lasting answer", decision)
	}
}
