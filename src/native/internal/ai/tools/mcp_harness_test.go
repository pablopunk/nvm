package tools

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/effects"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

// fakeToolServerHost is the MCP servers host as the chat tools see it: a fixed server list, tool lists per server,
// and an Invoke that records what it was given and answers with result or err.
type fakeToolServerHost struct {
	mu        sync.Mutex
	overviews []toolservers.ServerOverview
	tools     map[string][]toolservers.ToolDefinition
	// launches overrides a server's launch fingerprint, as a replaced program or endpoint under one id has another.
	launches map[string]string
	listed   []string
	invoked  []fakeInvocation
	result   toolservers.ToolResult
	err      error
}

type fakeInvocation struct {
	caller    toolservers.Caller
	ref       toolservers.ToolRef
	arguments string
}

func (f *fakeToolServerHost) Overview(context.Context) ([]toolservers.ServerOverview, error) {
	return f.overviews, nil
}

func (f *fakeToolServerHost) CatalogTools(_ context.Context, serverID string) (toolservers.Catalog, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listed = append(f.listed, serverID)
	return f.catalogOf(serverID), nil
}

// catalogOf is the catalog of serverID under its current launch: "launch-<id>" unless launches overrides it.
func (f *fakeToolServerHost) catalogOf(serverID string) toolservers.Catalog {
	launch := "launch-" + serverID
	if override, ok := f.launches[serverID]; ok {
		launch = override
	}
	return toolservers.Catalog{ServerID: serverID, LaunchFingerprint: launch, BindingsFingerprint: "bindings", Tools: listedAsTheHostScrubsThem(f.tools[serverID])}
}

// listedAsTheHostScrubsThem are tools as CatalogTools returns them: each carrying the hash of its unredacted definition.
func listedAsTheHostScrubsThem(tools []toolservers.ToolDefinition) []toolservers.ToolDefinition {
	listed := make([]toolservers.ToolDefinition, 0, len(tools))
	for _, tool := range tools {
		tool.SourceFingerprint = tool.Fingerprint()
		listed = append(listed, tool)
	}
	return listed
}

func (f *fakeToolServerHost) Invoke(_ context.Context, caller toolservers.Caller, ref toolservers.ToolRef, arguments json.RawMessage) (toolservers.ToolResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.invoked = append(f.invoked, fakeInvocation{caller: caller, ref: ref, arguments: string(arguments)})
	return f.result, f.err
}

// mcpTurn is one chat turn of the MCP tools: its own handles, private data record and nested calls.
type mcpTurn struct {
	ctx     context.Context
	private *agent.PrivateData
	steps   *recordingSteps
}

// newMCPTurn is a turn of chat c1 the user typed.
func newMCPTurn() mcpTurn {
	return mcpTurnOver(effects.WithUserPresence(context.Background()))
}

// newBackgroundMCPTurn is a turn of chat c1 nobody typed, such as an extension's prompt.
func newBackgroundMCPTurn() mcpTurn {
	return mcpTurnOver(context.Background())
}

func mcpTurnOver(parent context.Context) mcpTurn {
	private, steps := &agent.PrivateData{}, &recordingSteps{allow: true}
	ctx := agent.WithConversation(agent.WithHandles(parent, &agent.Handles{}), "c1")
	ctx = agent.WithSubCalls(agent.WithPrivateData(ctx, private), steps)
	return mcpTurn{ctx: ctx, private: private, steps: steps}
}

// runMCP runs the MCP tool name of tools in turn with args and returns its result.
func runMCP(t *testing.T, tools mcpTools, turn mcpTurn, name, args string) agent.Result {
	t.Helper()
	for _, tool := range tools.all() {
		if tool.Name != name {
			continue
		}
		if err := agent.ValidateArguments(tool.Schema, json.RawMessage(args)); err != nil {
			t.Fatalf("%s %s: %v", name, args, err)
		}
		result, err := tool.Run(turn.ctx, json.RawMessage(args))
		if err != nil {
			t.Fatalf("%s %s: %v", name, args, err)
		}
		if result.Private {
			turn.private.MarkReadFrom(result.PrivateSources...)
		}
		return result
	}
	t.Fatalf("no MCP tool %q", name)
	return agent.Result{}
}

// findReplyOf decodes the reply of find_mcp_tools out of its untrusted block.
func findReplyOf(t *testing.T, result agent.Result) mcpFindReply {
	t.Helper()
	const open, closing = "<untrusted-content>\n", "\n</untrusted-content>"
	start, end := strings.Index(result.Text, open), strings.Index(result.Text, closing)
	if start < 0 || end < start {
		t.Fatalf("the reply is not one untrusted block: %q", result.Text)
	}
	var reply mcpFindReply
	body := result.Text[start+len(open) : end]
	if err := json.Unmarshal([]byte(body), &reply); err != nil {
		t.Fatalf("reply %q: %v", body, err)
	}
	return reply
}

// recordingSteps is the chat's nested-call port: it records each step and answers every question with allow, and
// with scope when the question offers it.
type recordingSteps struct {
	mu    sync.Mutex
	allow bool
	scope agent.AnswerScope
	steps []*recordedStep
}

type recordedStep struct {
	label, detail string
	asked         bool
	offered       []agent.AnswerScope
	status        agent.CallStatus
}

func (r *recordingSteps) Begin(label, detail string) agent.SubCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	step := &recordedStep{label: label, detail: detail}
	r.steps = append(r.steps, step)
	return &recordingStep{step: step, allow: r.allow, scope: r.scope}
}

type recordingStep struct {
	step  *recordedStep
	allow bool
	scope agent.AnswerScope
}

func (s *recordingStep) Ask(context.Context) (bool, error) {
	s.step.asked = true
	return s.allow, nil
}

func (s *recordingStep) AskScoped(_ context.Context, scopes []agent.AnswerScope) (agent.Answer, error) {
	s.step.asked, s.step.offered = true, scopes
	for _, offered := range scopes {
		if offered == s.scope && s.allow {
			return agent.Answer{Allowed: true, Scope: s.scope}, nil
		}
	}
	return agent.Answer{Allowed: s.allow}, nil
}

func (s *recordingStep) End(status agent.CallStatus, _, _ string) {
	s.step.status = status
}

func readyServer(id string) toolservers.ServerOverview {
	return toolservers.ServerOverview{ID: id, Status: toolservers.StatusReady}
}

func definition(name, description string) toolservers.ToolDefinition {
	return toolservers.ToolDefinition{Name: name, Title: name, Description: description, InputSchema: json.RawMessage(`{"type":"object"}`)}
}
