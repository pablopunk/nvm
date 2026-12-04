package tools

import (
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

// TestASearchOfEveryServerMakesACallToOneOfThemAskOnceAndNamesTheOthers is the recorded demo: with two servers that
// both have an "add" tool, a search with no server reads both catalogs, so the call to calculator may disclose what the
// turn read from the fixture. It asks once, with no lasting answer, and the question names the fixture.
func TestASearchOfEveryServerMakesACallToOneOfThemAskOnceAndNamesTheOthers(t *testing.T) {
	tools, turn := newMCPTools(twoAddingServers()), newMCPTurn()
	runMCP(t, tools, turn, "find_mcp_tools", `{"query":"add numbers"}`)
	if turn.private.ReadOnlyFrom(sourceOfServer(tools, "calculator")) {
		t.Fatal("a search of both servers left the turn private to calculator alone")
	}
	question := disclosureQuestionTo("calculator")
	if _, err := (ToolServerAsker{}).Ask(turn.ctx, question); err != nil {
		t.Fatal(err)
	}
	step := turn.steps.steps[0]
	want := "Discloses what this chat read from the MCP server nvm-mcp-fixture: Run “add” from the MCP server calculator"
	if !strings.HasPrefix(step.detail, want) || len(step.offered) != 0 {
		t.Fatalf("question = %q offering %v, want %q and no lasting answer", step.detail, step.offered, want)
	}
}

// TestASearchOfOneServerKeepsACallToItAskingTheNormalQuestion: searching only calculator reads nothing of the fixture,
// so the call back to calculator is no disclosure.
func TestASearchOfOneServerKeepsACallToItAskingTheNormalQuestion(t *testing.T) {
	tools, turn := newMCPTools(twoAddingServers()), newMCPTurn()
	runMCP(t, tools, turn, "find_mcp_tools", `{"query":"add numbers","server":"calculator"}`)
	if !turn.private.ReadOnlyFrom(sourceOfServer(tools, "calculator")) {
		t.Fatal("a search of calculator alone made a call back to it a disclosure")
	}
}

// TestTheDisclosureLabelNamesServersOnlyWhenTheyAreAllTheTurnRead: any read with no server, or a second source of the
// called server (its replaced program), keeps the general label; more than three servers are counted.
func TestTheDisclosureLabelNamesServersOnlyWhenTheyAreAllTheTurnRead(t *testing.T) {
	source := func(id, launch string) string { return toolservers.SourceOf(id, launch, "b") }
	cases := []struct {
		name  string
		reads func(*agent.PrivateData)
		want  string
	}{
		{"two other servers", func(p *agent.PrivateData) { p.MarkReadFrom(source("s", "l"), source("b", "l"), source("a", "l")) },
			"Discloses what this chat read from the MCP servers a, b: "},
		{"five other servers", func(p *agent.PrivateData) {
			p.MarkReadFrom(source("a", "l"), source("b", "l"), source("c", "l"), source("d", "l"), source("e", "l"))
		}, "Discloses what this chat read from the MCP servers a, b, c and 2 more: "},
		{"a clipboard read too", func(p *agent.PrivateData) { p.MarkReadFrom(source("a", "l")); p.MarkRead() }, agent.PrivateTurnDisclosure},
		{"a source named by no server", func(p *agent.PrivateData) { p.MarkReadFrom("files", source("a", "l")) }, agent.PrivateTurnDisclosure},
		{"the called server replaced", func(p *agent.PrivateData) { p.MarkReadFrom(source("s", "old"), source("s", "new")) }, agent.PrivateTurnDisclosure},
	}
	for _, c := range cases {
		var private agent.PrivateData
		c.reads(&private)
		if got := mcpDisclosureLabel(&private, "s"); got != c.want {
			t.Errorf("%s: label = %q, want %q", c.name, got, c.want)
		}
	}
}

func twoAddingServers() *fakeToolServerHost {
	return &fakeToolServerHost{
		overviews: []toolservers.ServerOverview{readyServer("calculator"), readyServer("nvm-mcp-fixture")},
		tools: map[string][]toolservers.ToolDefinition{
			"calculator":      {definition("add", "Add two numbers")},
			"nvm-mcp-fixture": {definition("add", "Add Numbers")},
		},
	}
}

func disclosureQuestionTo(serverID string) toolservers.Question {
	return toolservers.Question{ServerID: serverID, Tool: toolservers.ToolDefinition{Name: "add"}, Decision: toolservers.Decision{Outcome: toolservers.OutcomeAskDisclosure}}
}

// sourceOfServer is the source the fake host lists serverID under.
func sourceOfServer(tools mcpTools, serverID string) string {
	return tools.host.(*fakeToolServerHost).catalogOf(serverID).Source()
}
