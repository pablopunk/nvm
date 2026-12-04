//go:build rig

package rigtest

import (
	"os"
	"testing"
	"time"
)

const (
	mcpExtensionTitle = "MCP tools fixture"
	// mcpAccessDetailsLabel names the host's details page, the editor that holds the whole request.
	mcpAccessDetailsLabel = "MCP tool access details"
)

// TestJourneyJ36AnExtensionCallsAnMCPToolOnlyAfterTheUserAllowsIt is J36: with the fixture server in mcp.json and the
// acme.mcptools fixture enabled through its review, the extension's call of "add" is refused in host words. The user
// opens the server's tools in MCP Servers, which accepts the hand-written entry and lists its tools; then the
// extension's row asks for access. The host's question offers Allow only after its details, a wrapping page that
// names the extension and its id, the tool, and exactly what the server runs, were opened. Allow stores the grant, and
// the same call then returns the sum.
// The fixture server is built by scripts/rig/run-journeys.sh from features/toolservers/testdata.
func TestJourneyJ36AnExtensionCallsAnMCPToolOnlyAfterTheUserAllowsIt(t *testing.T) {
	server := os.Getenv("NVM_RIG_MCP_SERVER")
	if server == "" {
		t.Fatal("NVM_RIG_MCP_SERVER is empty: build the fixture server first (scripts/rig/run-journeys.sh)")
	}
	home := t.TempDir()
	seedMCPConfig(t, home, server)
	seedExtensionFolder(t, home, "acme.mcptools")
	app := Launch(t, Options{Home: home})
	openExtensionsView(t, app)
	enableThroughReview(t, app, "mcp tools fixture", mcpExtensionTitle)
	hidePalette(t, app)

	runRootCommand(t, app, mcpExtensionTitle+": add 2 and 3")
	waitForText(t, app, "Not allowed", mcpStartWait)
	waitForText(t, app, "needs your grant", elementWait)
	shoot(t, app, "j36-1-refused-without-a-grant")
	hidePalette(t, app)

	must(t, app.SummonPalette())
	must(t, app.Type("mcp servers"))
	waitForText(t, app, "Tool servers the AI can use", elementWait)
	must(t, app.Key("Return"))
	waitForText(t, app, "nvm-mcp-fixture", streamWait)
	must(t, app.Key("Return"))
	waitForText(t, app, "Add Numbers", mcpStartWait)
	hidePalette(t, app)

	runRootCommand(t, app, mcpExtensionTitle+": allow add")
	waitForRow(t, app, "Ask for access to add", elementWait)
	must(t, app.Key("Return"))
	waitForRow(t, app, "Show Details", mcpStartWait)
	waitForRow(t, app, "Don’t Allow", elementWait)
	assertNoRow(t, app, "Allow")
	must(t, app.Key("Return"))
	waitForText(t, app, mcpAccessDetailsLabel, elementWait)
	shoot(t, app, "j36-2-host-shows-the-whole-request")
	must(t, app.Key("Escape"))
	waitForRow(t, app, "Allow", elementWait)
	shoot(t, app, "j36-3-allow-after-reading")
	must(t, app.Key("Return"))
	waitForRowGone(t, app, "Show Details", mcpStartWait)
	hidePalette(t, app)

	runRootCommand(t, app, mcpExtensionTitle+": add 2 and 3")
	waitForText(t, app, "Answer of add", mcpStartWait)
	waitForText(t, app, "5", elementWait)
	shoot(t, app, "j36-4-sum-after-the-grant")
}

// runRootCommand summons the palette, types a command's title and runs the row that shows it.
func runRootCommand(t *testing.T, app *App, title string) {
	t.Helper()
	must(t, app.SummonPalette())
	must(t, app.Type(title))
	waitForRow(t, app, title, clipWait)
	must(t, app.Key("Return"))
}

// waitForRowGone waits until no palette row is labelled exactly label, such as a question the user answered.
func waitForRowGone(t *testing.T, app *App, label string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		tree, err := app.Tree()
		must(t, err)
		if !treeHasLabel(tree.Nodes, label) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the palette still shows a row labelled %q after %s", label, timeout)
		}
		time.Sleep(pollInterval)
	}
}

func treeHasLabel(nodes []Node, label string) bool {
	for _, node := range nodes {
		if node.Label == label {
			return true
		}
	}
	return false
}
