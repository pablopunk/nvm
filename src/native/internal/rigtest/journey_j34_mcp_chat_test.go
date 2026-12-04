//go:build rig

package rigtest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/fixtures"
)

const (
	mcpChatServerID = "fixture"
	mcpChatDone     = "MCP-CHAT-DONE-MARK"
	mcpChatLater    = "MCP-CHAT-LATER-MARK"
	// mcpChatQuestion is the question the host writes from its own data: the server's id and the tool's name.
	mcpChatQuestion = "Run “add” from the MCP server " + mcpChatServerID
)

// TestJourneyJ34ChatCallsAnMCPToolAfterOneQuestion is J34: with the fixture server in mcp.json, the built-in AI (the
// fake backend plays the model) searches the MCP tools, which starts the server cold in the same turn, then calls "add".
// The turn read only the fixture's own catalog, so the chat's approval row asks with host text and offers "Allow for
// This Chat" and "Always Allow" too; a click on Allow runs the call once, the model reads the sum inside an untrusted
// block in that turn, and the next turn's request no longer holds it.
// The fixture server is built by scripts/rig/run-journeys.sh from features/toolservers/testdata.
func TestJourneyJ34ChatCallsAnMCPToolAfterOneQuestion(t *testing.T) {
	server := os.Getenv("NVM_RIG_MCP_SERVER")
	if server == "" {
		t.Fatal("NVM_RIG_MCP_SERVER is empty: build the fixture server first (scripts/rig/run-journeys.sh)")
	}
	home := t.TempDir()
	seedMCPConfig(t, home, server)
	app, fake := launchSignedInWithScript(t, home, scriptOf(
		[]fixtures.ScriptedReply{
			fixtures.ToolCallReply("", mcpToolCall(t, "call_find", "find_mcp_tools", map[string]any{"query": "add numbers"})),
			fixtures.ToolCallReply("", mcpToolCall(t, "call_add", "call_mcp_tool", map[string]any{
				"id": mcpChatServerID + "/add", "arguments": map[string]any{"a": 2, "b": 3},
			})),
			fixtures.TextReply(mcpChatDone),
		},
		answerTurn(mcpChatLater),
	))

	askFirstQuestion(t, app, "Add 2 and 3 with my MCP server")
	waitForApproval(t, app, mcpChatQuestion)
	waitForText(t, app, "Always Allow", elementWait)
	waitForText(t, app, "Allow for This Chat", elementWait)
	shoot(t, app, "j34-1-asks-before-the-call")
	allowApproval(t, app)
	waitForTurnEnd(t, app, mcpChatDone)
	modelReceived(t, fake, "Result of the MCP tool", mcpChatServerID+"/add")
	if !strings.Contains(lastProgramResult(t, fake), `5`) {
		t.Fatal("the model did not receive the sum")
	}
	shoot(t, app, "j34-2-result-after-one-question")

	askFollowUp(t, app, "Thanks")
	waitForTurnEnd(t, app, mcpChatLater)
	if later := lastProgramResult(t, fake); strings.Contains(later, "Result of the MCP tool") {
		t.Fatalf("the next turn replays the MCP result: %q", tailOf(later, 600))
	}
	shoot(t, app, "j34-3-next-turn-keeps-no-result")
}

// seedMCPConfig writes mcp.json in the shared folder with the fixture server, as the user would by hand: the host
// accepts a server it sees for the first time as written.
func seedMCPConfig(t *testing.T, home, server string) {
	t.Helper()
	config, err := json.Marshal(map[string]any{"mcpServers": map[string]any{mcpChatServerID: map[string]any{"command": server}}})
	must(t, err)
	dir := filepath.Join(home, ".config", "nevermind")
	must(t, os.MkdirAll(dir, 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "mcp.json"), config, 0o600))
}

// mcpToolCall is one call of an MCP chat tool, as the model sends it.
func mcpToolCall(t *testing.T, id, name string, args map[string]any) fixtures.ToolCall {
	t.Helper()
	encoded, err := json.Marshal(args)
	must(t, err)
	return fixtures.ToolCall{ID: id, Name: name, Arguments: []string{string(encoded)}}
}
