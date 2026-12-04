package app

import (
	"context"
	"io"
	"testing"

	"github.com/pablopunk/nvm/native/internal/design/golden"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	toolserversbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/toolservers"
	"github.com/pablopunk/nvm/native/internal/ext/services"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/palette/extview"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

const goldenMCPConfigPath = "/home/acme/.config/nevermind/mcp.json"

// goldenMCPServers is one server in each state the list shows without starting anything: idle with an unpinned
// package, needs credential, changed since approval, disabled and unavailable.
const goldenMCPServers = `{"mcpServers":{
  "memory":{"command":"npx","args":["-y","@modelcontextprotocol/server-memory"]},
  "github":{"command":"github-mcp","env":{"GITHUB_PERSONAL_ACCESS_TOKEN":"${secret:token}"}},
  "fixture":{"command":"/usr/local/bin/nvm-mcp-fixture"},
  "old":{"command":"old-mcp","disabled":true},
  "legacy":{"type":"sse","url":"https://example.com/sse"}
}}`

func idleProgram(context.Context, io.Reader, io.Writer, io.Writer, map[string]string) {}

// goldenToolServers is a host over fakes holding config, with every server the user approved; the fixture's program is
// then replaced at the same path, so it shows changed since approval.
func goldenToolServers(t *testing.T, config string) *services.ToolServersPort {
	t.Helper()
	files, programs := fake.NewFS(), fake.NewLocalPrograms()
	files.Seed(goldenMCPConfigPath, []byte(config))
	for _, program := range []string{"/usr/local/bin/npx", "/usr/local/bin/github-mcp", "/usr/local/bin/nvm-mcp-fixture", "/usr/local/bin/old-mcp"} {
		programs.Install(program, idleProgram)
	}
	ledger := toolservers.NewMemoryLedger()
	host := toolservers.NewHost(toolservers.HostDeps{
		File: toolservers.OpenConfigFile(files, goldenMCPConfigPath), Programs: programs, HTTP: &fake.ToolServerHTTP{},
		Keychain: fake.NewKeychain(), Ledger: ledger, Clock: fake.NewClock(),
	})
	t.Cleanup(host.RetireAll)
	overviews, err := host.Overview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, overview := range overviews {
		if overview.Plan != nil {
			toolservers.ApproveLaunch(ledger, *overview.Plan, toolservers.ApprovedInPalette)
		}
	}
	programs.Replace("/usr/local/bin/nvm-mcp-fixture")
	if _, err := host.Overview(context.Background()); err != nil {
		t.Fatal(err)
	}
	return &services.ToolServersPort{Host: host}
}

// openMCPServers opens the MCP Servers built-in's list over the given servers.
func openMCPServers(t *testing.T, config string) *App {
	t.Helper()
	return openMCPServersOver(t, goldenToolServers(t, config))
}

// openMCPServersOver opens the MCP Servers built-in's list over port.
func openMCPServersOver(t *testing.T, port *services.ToolServersPort) *App {
	t.Helper()
	p := goldenPalette(t)
	surfaces := paletteSurfaces(p)
	surfaces.toolServers = port
	p.exts.mgr.Store(newFixtureManagerWithSurfaces(t, p, surfaces))
	result, ok := p.builtInRun(toolserversbuiltin.ID, toolserversbuiltin.CommandID)
	if !ok || result.View == nil {
		t.Fatalf("MCP Servers did not open: %+v", result)
	}
	firstPaintOnly(result.View)
	goldenOpen(p, p.openBuiltInSession(extview.NewSession(p.extensionViewDeps(p.extensionManager()), toolserversbuiltin.ID, *result.View, nil)))
	return p
}

// TestMCPServersPageGoldens renders the MCP Servers list with a server in each state, its action menu on the server that
// needs a credential, and the empty list with its setup rows.
func TestMCPServersPageGoldens(t *testing.T) {
	p := openMCPServers(t, goldenMCPServers)
	golden.AssertMatrix(t, "mcp-servers-list", p.View, paletteGoldens)

	p = openMCPServers(t, goldenMCPServers)
	p.Choose(1)
	p.OpenActionMenu(1)
	golden.AssertMatrix(t, "mcp-servers-actions", p.View, paletteGoldens)

	p = openMCPServers(t, `{"mcpServers":{}}`)
	golden.AssertMatrix(t, "mcp-servers-empty", p.View, paletteGoldens)
}

// firstPaintOnly drops the view's after-paint refresh. A golden renders the first paint, the cached rows; the refresh
// patches them on the UI thread, which a golden render does not have, so it would race the frame.
func firstPaintOnly(view *api.View) {
	view.Refresh = nil
}
