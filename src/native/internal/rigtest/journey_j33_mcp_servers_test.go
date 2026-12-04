//go:build rig

package rigtest

import (
	"os"
	"testing"
	"time"
)

// mcpStartWait bounds the first start of the fixture server: the host fingerprints the program, starts it, initializes
// the session and lists its tools.
const mcpStartWait = 20 * time.Second

// TestJourneyJ33AddApproveAndInspectAnMCPServer is J33: from an empty MCP Servers list, "Add MCP Server" takes the
// fixture server's path in the host-owned editor (Ctrl+Enter submits), the preview shows exactly what will run, Save
// writes mcp.json and approves that plan, the list shows the server Idle, and Enter starts it and lists its three tools
// with their hints.
// The fixture server is built by scripts/rig/run-journeys.sh from features/toolservers/testdata.
func TestJourneyJ33AddApproveAndInspectAnMCPServer(t *testing.T) {
	server := os.Getenv("NVM_RIG_MCP_SERVER")
	if server == "" {
		t.Fatal("NVM_RIG_MCP_SERVER is empty: build the fixture server first (scripts/rig/run-journeys.sh)")
	}
	app := Launch(t, Options{})
	must(t, app.SummonPalette())
	must(t, app.Type("mcp servers"))
	waitForText(t, app, "Tool servers the AI can use", elementWait)
	must(t, app.Key("Return"))
	waitForText(t, app, "Add MCP Server", elementWait)
	waitForText(t, app, "Paste Config", elementWait)
	shoot(t, app, "j33-1-empty-list")

	must(t, app.Key("Return"))
	waitForText(t, app, "npx -y @modelcontextprotocol/server-memory", elementWait)
	must(t, app.Type(server))
	must(t, app.Key("ctrl+Return"))
	waitForText(t, app, "Save 1 server", streamWait)
	waitForText(t, app, "Runs "+server, elementWait)
	shoot(t, app, "j33-2-preview-before-approval")

	must(t, app.Type("save"))
	waitForText(t, app, "Save 1 server", elementWait)
	must(t, app.Key("Return"))
	waitForText(t, app, "nvm-mcp-fixture", streamWait)
	waitForText(t, app, "Idle", streamWait)
	shoot(t, app, "j33-3-approved-and-idle")

	must(t, app.Key("Return"))
	waitForText(t, app, "Add Numbers", mcpStartWait)
	waitForText(t, app, "Wipe Everything", elementWait)
	waitForText(t, app, "Destructive", elementWait)
	shoot(t, app, "j33-4-tools")

	must(t, app.Key("Escape"))
	// The row folds its second accessory, the tool count, into "Ready +1".
	waitForText(t, app, "Ready +1", streamWait)
	shoot(t, app, "j33-5-ready-with-tools")
}

// waitForText waits until an element of the palette shows text, such as a row's subtitle or accessory.
func waitForText(t *testing.T, app *App, text string, timeout time.Duration) {
	t.Helper()
	_, err := app.WaitFor(text, timeout)
	must(t, err)
}
