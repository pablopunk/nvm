//go:build rig

package rigtest

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestJourneyJ37SignInToARemoteMCPServer is J37: a remote server in mcp.json answers its first start with 401, so MCP
// Servers shows it as needing a sign-in. Enter on the row signs in: the host opens the server's sign-in page, the rig's
// URL opener follows it like a browser that approves at once (the rig cannot drive a real browser), the loopback
// redirect comes back, and the tokens go to the launch's in-memory keychain (the rig image has no Secret Service). The
// server then starts with the token and lists its tools.
// The fake OAuth server is built by scripts/rig/run-journeys.sh from features/toolservers/testdata/oauthserver.
func TestJourneyJ37SignInToARemoteMCPServer(t *testing.T) {
	url := startOAuthFixture(t)
	t.Setenv("NVM_RIG_MEMORY_KEYCHAIN", "1")
	home := t.TempDir()
	seedRemoteMCPServer(t, home, "linear", url)
	app := Launch(t, Options{Home: home})

	openMCPServers(t, app)
	waitForText(t, app, "linear", streamWait)
	must(t, app.Key("Return"))
	waitForText(t, app, "sign in", mcpStartWait)
	shoot(t, app, "j37-1-first-start-needs-sign-in")
	hidePalette(t, app)

	openMCPServers(t, app)
	waitForText(t, app, "Needs sign-in", streamWait)
	shoot(t, app, "j37-2-list-needs-sign-in")
	must(t, app.Key("Return"))
	waitUntilSignedIn(t, app)
	shoot(t, app, "j37-3-signed-in")
	must(t, app.Key("Return"))
	waitForText(t, app, "Who Am I", mcpStartWait)
	shoot(t, app, "j37-4-tools-after-sign-in")
}

// waitUntilSignedIn reopens MCP Servers until its row says the sign-in finished: the sign-in runs off the UI thread,
// and the list refreshes its rows once each time it opens.
func waitUntilSignedIn(t *testing.T, app *App) {
	t.Helper()
	for attempt := 1; ; attempt++ {
		hidePalette(t, app)
		openMCPServers(t, app)
		if _, err := app.WaitFor("Sign-in: signed in", elementWait); err == nil {
			return
		} else if attempt == 6 {
			t.Fatalf("the row never said the sign-in finished: %v", err)
		}
	}
}

// startOAuthFixture runs the fake OAuth MCP server and returns its MCP URL.
func startOAuthFixture(t *testing.T) string {
	t.Helper()
	binary := os.Getenv("NVM_RIG_OAUTH_SERVER")
	if binary == "" {
		t.Fatal("NVM_RIG_OAUTH_SERVER is empty: build the fake OAuth server first (scripts/rig/run-journeys.sh)")
	}
	cmd := exec.Command(binary)
	stdout, err := cmd.StdoutPipe()
	must(t, err)
	must(t, cmd.Start())
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	line, err := bufio.NewReader(stdout).ReadString('\n')
	must(t, err)
	return strings.TrimSpace(line)
}

func seedRemoteMCPServer(t *testing.T, home, id, url string) {
	t.Helper()
	config, err := json.Marshal(map[string]any{"mcpServers": map[string]any{id: map[string]any{"type": "http", "url": url}}})
	must(t, err)
	dir := filepath.Join(home, ".config", "nevermind")
	must(t, os.MkdirAll(dir, 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "mcp.json"), config, 0o600))
}

// openMCPServers opens the MCP Servers list, which refreshes its rows after paint.
func openMCPServers(t *testing.T, app *App) {
	t.Helper()
	must(t, app.SummonPalette())
	must(t, app.Type("mcp servers"))
	waitForText(t, app, "Tool servers the AI can use", elementWait)
	must(t, app.Key("Return"))
}
