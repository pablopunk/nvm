//go:build rig

package rigtest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/pablopunk/nvm/native/internal/fixtures"
)

const (
	mcpTwoServersDone = "MCP-TWO-SERVERS-DONE-MARK"
	// mcpOtherServerDisclosure opens the question of a call after a search that read another server's catalog.
	mcpOtherServerDisclosure = "Discloses what this chat read from the MCP server "
)

// TestJourneyJ34bSearchingEveryServerAsksOnceAndNamesTheOtherServer is J34b, the recorded demo's fault report: with
// the fixture server in mcp.json under two ids, both with an "add" tool, a search with no server reads both catalogs.
// The call to one of them may then disclose what the turn read from the other, so the row asks once, names the other
// server, and offers no lasting answer (docs/mcp-plan.md §12). J34 is the same call after reading one server only.
func TestJourneyJ34bSearchingEveryServerAsksOnceAndNamesTheOtherServer(t *testing.T) {
	server := os.Getenv("NVM_RIG_MCP_SERVER")
	if server == "" {
		t.Fatal("NVM_RIG_MCP_SERVER is empty: build the fixture server first (scripts/rig/run-journeys.sh)")
	}
	home := t.TempDir()
	seedMCPServers(t, home, server, "adder-one", "adder-two")
	app, _ := launchSignedInWithScript(t, home, scriptOf([]fixtures.ScriptedReply{
		fixtures.ToolCallReply("", mcpToolCall(t, "call_find", "find_mcp_tools", map[string]any{"query": "add numbers"})),
		fixtures.ToolCallReply("", mcpToolCall(t, "call_add", "call_mcp_tool", map[string]any{
			"id": "t1", "arguments": map[string]any{"a": 2, "b": 3},
		})),
		fixtures.TextReply(mcpTwoServersDone),
	}))

	askFirstQuestion(t, app, "Add 2 and 3 with my MCP server")
	waitForApproval(t, app, mcpOtherServerDisclosure)
	if paletteShows(t, app, "Always Allow") || paletteShows(t, app, "Allow for This Chat") {
		shoot(t, app, "j34b-offers-a-lasting-answer")
		t.Fatal("a call that may disclose another server's data offers a lasting answer")
	}
	shoot(t, app, "j34b-1-asks-once-naming-the-other-server")
	allowApproval(t, app)
	waitForTurnEnd(t, app, mcpTwoServersDone)
	shoot(t, app, "j34b-2-result-after-one-question")
}

// seedMCPServers writes mcp.json in the shared folder with command under each of ids.
func seedMCPServers(t *testing.T, home, command string, ids ...string) {
	t.Helper()
	servers := map[string]any{}
	for _, id := range ids {
		servers[id] = map[string]any{"command": command}
	}
	config, err := json.Marshal(map[string]any{"mcpServers": servers})
	must(t, err)
	dir := filepath.Join(home, ".config", "nevermind")
	must(t, os.MkdirAll(dir, 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "mcp.json"), config, 0o600))
}
