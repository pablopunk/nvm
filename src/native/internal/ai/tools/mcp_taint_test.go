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
	runMCP(t, tools, turn, "get_mcp_tool_schema", `{"id":"t1"}`)
	runMCP(t, tools, turn, "call_mcp_tool", `{"id":"t1"}`)
	if decision := lastDecision(t, host); decision.Outcome != toolservers.OutcomeAsk || len(decision.Scopes) != 2 {
		t.Fatalf("decision = %+v, want the question with lasting answers", decision)
	}
	if host.invoked[0].caller.ChatID != "c1" {
		t.Fatalf("chat id = %q, want the turn's chat for an \"Allow for this chat\" grant", host.invoked[0].caller.ChatID)
	}
}

// TestSearchingTwoServersThenCallingOneAsksTheDisclosureQuestion: y's catalog is private to x, so a call to x after a
// search that listed both asks the one-shot question.
func TestSearchingTwoServersThenCallingOneAsksTheDisclosureQuestion(t *testing.T) {
	host := twoServerHost()
	tools, turn := newMCPTools(host), newMCPTurn()
	runMCP(t, tools, turn, "find_mcp_tools", `{"query":"echo"}`)
	runMCP(t, tools, turn, "call_mcp_tool", `{"id":"t1"}`)
	if decision := lastDecision(t, host); decision.Outcome != toolservers.OutcomeAskDisclosure || len(decision.Scopes) != 0 {
		t.Fatalf("decision = %+v, want the one-shot disclosure question", decision)
	}
}

// TestACallResultFromOneServerMakesACallToAnotherAskTheDisclosureQuestion: ids minted without a search keep the
// catalog out of it, so only x's answer is private to y; once y answered too, a call to x asks the one-shot question.
func TestACallResultFromOneServerMakesACallToAnotherAskTheDisclosureQuestion(t *testing.T) {
	host := twoServerHost()
	tools, turn := newMCPTools(host), newMCPTurn()
	turnCatalog, err := tools.turns.of(turn.ctx)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, server := range []string{"x", "y"} {
		listed := host.catalogOf(server)
		ids[server] = turnCatalog.mint(catalogToolOf(listed, listed.Tools[0]))
	}
	runMCP(t, tools, turn, "call_mcp_tool", `{"id":"`+ids["x"]+`"}`)
	if decision := lastDecision(t, host); decision.Outcome != toolservers.OutcomeAsk {
		t.Fatalf("first call = %+v, want the normal question", decision)
	}
	runMCP(t, tools, turn, "call_mcp_tool", `{"id":"`+ids["y"]+`"}`)
	if decision := lastDecision(t, host); decision.Outcome != toolservers.OutcomeAskDisclosure {
		t.Fatalf("call to y after x's answer = %+v, want the disclosure question", decision)
	}
	runMCP(t, tools, turn, "call_mcp_tool", `{"id":"t1"}`)
	if decision := lastDecision(t, host); decision.Outcome != toolservers.OutcomeAskDisclosure {
		t.Fatalf("call to x after y's answer = %+v, want the disclosure question", decision)
	}
}

// TestAReplacedServerUnderTheSameIDIsAnotherSource: data read from x under one launch plan is private to x under
// another, so a replaced program or endpoint gets the one-shot disclosure question.
func TestAReplacedServerUnderTheSameIDIsAnotherSource(t *testing.T) {
	host := twoServerHost()
	tools, turn := newMCPTools(host), newMCPTurn()
	runMCP(t, tools, turn, "find_mcp_tools", `{"query":"echo","server":"x"}`)
	host.launches = map[string]string{"x": "launch-x-replaced"}
	turnCatalog, err := tools.turns.of(turn.ctx)
	if err != nil {
		t.Fatal(err)
	}
	replaced := host.catalogOf("x")
	id := turnCatalog.mint(catalogToolOf(replaced, replaced.Tools[0]))
	if id == "t1" {
		t.Fatal("the replaced server's tool kept the old identity's id")
	}
	runMCP(t, tools, turn, "call_mcp_tool", `{"id":"`+id+`"}`)
	if decision := lastDecision(t, host); decision.Outcome != toolservers.OutcomeAskDisclosure {
		t.Fatalf("call to the replaced x = %+v, want the disclosure question", decision)
	}
	if ref := host.invoked[0].ref; ref.LaunchFingerprint != "launch-x-replaced" {
		t.Fatalf("ref = %+v, want the replaced identity", ref)
	}
}

// TestATurnNobodyTypedCallsAsABackgroundRun: an extension's prompt or a regenerate is not the user's, so its calls
// follow the background policy: no question, no lasting grant offered, refused without a background grant.
func TestATurnNobodyTypedCallsAsABackgroundRun(t *testing.T) {
	host := twoServerHost()
	tools, turn := newMCPTools(host), newBackgroundMCPTurn()
	runMCP(t, tools, turn, "find_mcp_tools", `{"query":"echo","server":"x"}`)
	runMCP(t, tools, turn, "call_mcp_tool", `{"id":"t1"}`)
	caller := host.invoked[0].caller
	if caller.Kind != toolservers.CallerBackground || caller.UserPresent || caller.ID != "chat:c1" {
		t.Fatalf("caller = %+v, want the chat's background run", caller)
	}
	if decision := toolservers.Decide(caller, false); decision.Outcome != toolservers.OutcomeRefuse || len(decision.Scopes) != 0 {
		t.Fatalf("decision = %+v, want a refusal without a question", decision)
	}
}
