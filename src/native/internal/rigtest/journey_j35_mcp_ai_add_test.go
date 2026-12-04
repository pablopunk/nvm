//go:build rig

package rigtest

import (
	"os"
	"testing"

	"github.com/pablopunk/nvm/native/internal/fixtures"
)

const (
	mcpAddServerID = "fixture"
	mcpAddDone     = "MCP-ADD-DONE-MARK"
	// mcpAddQuestion opens the host's preview of the proposal, the question Allow answers by saving it.
	mcpAddQuestion = "Add the MCP server " + mcpAddServerID
)

// TestJourneyJ35ChatAddsAnMCPServerThroughTheHostPreview is J35: with no mcp.json, the built-in AI (the fake backend
// plays the model) proposes the fixture server. The chat's approval row is the host's preview of it: the server and
// exactly what will run. A click on Allow saves that preview, which writes mcp.json and approves the plan shown; the
// model reads the host's summary, and MCP Servers then lists the server and starts it to show its tools.
// The fixture server is built by scripts/rig/run-journeys.sh from features/toolservers/testdata.
func TestJourneyJ35ChatAddsAnMCPServerThroughTheHostPreview(t *testing.T) {
	server := os.Getenv("NVM_RIG_MCP_SERVER")
	if server == "" {
		t.Fatal("NVM_RIG_MCP_SERVER is empty: build the fixture server first (scripts/rig/run-journeys.sh)")
	}
	home := t.TempDir()
	app, fake := launchSignedInWithScript(t, home, scriptOf([]fixtures.ScriptedReply{
		fixtures.ToolCallReply("", mcpToolCall(t, "call_add_server", "add_mcp_server", map[string]any{
			"id": mcpAddServerID, "command": server,
		})),
		fixtures.TextReply(mcpAddDone),
	}))

	askFirstQuestion(t, app, "Add my fixture MCP server")
	waitForApproval(t, app, mcpAddQuestion)
	waitForText(t, app, `Runs "`+server+`"`, elementWait)
	shoot(t, app, "j35-1-preview-asks-before-saving")

	allowApproval(t, app)
	waitForTurnEnd(t, app, mcpAddDone)
	modelReceived(t, fake, "Saved the MCP server "+mcpAddServerID+". Status: Idle.")
	shoot(t, app, "j35-2-saved-after-allow")

	hidePalette(t, app)
	must(t, app.SummonPalette())
	must(t, app.Type("mcp servers"))
	waitForText(t, app, "Tool servers the AI can use", elementWait)
	must(t, app.Key("Return"))
	waitForText(t, app, mcpAddServerID, streamWait)
	waitForText(t, app, "Idle", streamWait)
	shoot(t, app, "j35-3-listed-in-mcp-servers")

	must(t, app.Key("Return"))
	waitForText(t, app, "Add Numbers", mcpStartWait)
	shoot(t, app, "j35-4-tools")
}
