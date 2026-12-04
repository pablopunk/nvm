package tools

import (
	"encoding/json"
	"testing"

	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

// twoServerHost is servers x and y, each with an echo tool that answers "hi".
func twoServerHost() *fakeToolServerHost {
	return &fakeToolServerHost{
		overviews: []toolservers.ServerOverview{readyServer("x"), readyServer("y")},
		tools: map[string][]toolservers.ToolDefinition{
			"x": {definition("echo", "echo from x")}, "y": {definition("echo", "echo from y")},
		},
		result: toolservers.ToolResult{Content: json.RawMessage(`[{"type":"text","text":"hi"}]`)},
	}
}

// lastDecision is what the host's policy decides for the newest call's caller with no stored grant.
func lastDecision(t *testing.T, host *fakeToolServerHost) toolservers.Decision {
	t.Helper()
	if len(host.invoked) == 0 {
		t.Fatal("nothing was invoked")
	}
	return toolservers.Decide(host.invoked[len(host.invoked)-1].caller, false)
}

// TestSearchingAServerThenCallingItOffersLastingAnswers: a server's own catalog is no secret to it, so the call asks
// the normal question with "Allow for this chat" and "Always allow".
func TestSearchingAServerThenCallingItOffersLastingAnswers(t *testing.T) {
	host := twoServerHost()
	tools, turn := newMCPTools(host), newMCPTurn()
	runMCP(t, tools, turn, "find_mcp_tools", `{"query":"echo","server":"x"}`)
	runMCP(t, tools, turn, "get_mcp_tool_schema", `{"id":"x/echo"}`)
	runMCP(t, tools, turn, "call_mcp_tool", `{"id":"x/echo"}`)
	if decision := lastDecision(t, host); decision.Outcome != toolservers.OutcomeAsk || len(decision.Scopes) != 2 {
		t.Fatalf("decision = %+v, want the question with lasting answers", decision)
	}
	if host.invoked[0].caller.ChatID != "" {
		t.Fatalf("chat id = %q outside a conversation", host.invoked[0].caller.ChatID)
	}
}

// TestSearchingTwoServersThenCallingOneAsksTheDisclosureQuestion: y's catalog is private to x, so a call to x after a
// search that listed both asks the one-shot question.
func TestSearchingTwoServersThenCallingOneAsksTheDisclosureQuestion(t *testing.T) {
	host := twoServerHost()
	tools, turn := newMCPTools(host), newMCPTurn()
	runMCP(t, tools, turn, "find_mcp_tools", `{"query":"echo"}`)
	runMCP(t, tools, turn, "call_mcp_tool", `{"id":"x/echo"}`)
	if decision := lastDecision(t, host); decision.Outcome != toolservers.OutcomeAskDisclosure || len(decision.Scopes) != 0 {
		t.Fatalf("decision = %+v, want the one-shot disclosure question", decision)
	}
}

// TestACallResultFromOneServerMakesACallToAnotherAskTheDisclosureQuestion: ids minted without a search keep the
// catalog out of it, so only x's answer is private to y; once y answered too, a call to x asks the one-shot question.
func TestACallResultFromOneServerMakesACallToAnotherAskTheDisclosureQuestion(t *testing.T) {
	host := twoServerHost()
	tools, turn := newMCPTools(host), newMCPTurn()
	catalog, err := tools.turns.of(turn.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, server := range []string{"x", "y"} {
		catalog.mint(mcpCatalogTool{id: mcpIDOf(server, "echo"), serverID: server, definition: host.tools[server][0]})
	}
	runMCP(t, tools, turn, "call_mcp_tool", `{"id":"x/echo"}`)
	if decision := lastDecision(t, host); decision.Outcome != toolservers.OutcomeAsk {
		t.Fatalf("first call = %+v, want the normal question", decision)
	}
	runMCP(t, tools, turn, "call_mcp_tool", `{"id":"y/echo"}`)
	if decision := lastDecision(t, host); decision.Outcome != toolservers.OutcomeAskDisclosure {
		t.Fatalf("call to y after x's answer = %+v, want the disclosure question", decision)
	}
	runMCP(t, tools, turn, "call_mcp_tool", `{"id":"x/echo"}`)
	if decision := lastDecision(t, host); decision.Outcome != toolservers.OutcomeAskDisclosure {
		t.Fatalf("call to x after y's answer = %+v, want the disclosure question", decision)
	}
}
