package app

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// TestTheAccessQuestionNamesTheExtensionByTitleAndIDWithHiddenCharactersWrittenOut: a title or a tool name that hides
// a bidirectional mark or a line break shows it written out, and the id always follows the title.
func TestTheAccessQuestionNamesTheExtensionByTitleAndIDWithHiddenCharactersWrittenOut(t *testing.T) {
	requester := mcpRequester{title: "Weather\u202e", installation: toolservers.ExtensionInstallation{ID: "acme.weather", Revision: "r"}}
	offer := toolservers.AccessOffer{ServerID: "fixture", Tool: toolservers.ToolDefinition{Name: "add\nwipe"}}
	got := mcpAccessQuestion(requester, offer)
	want := `Allow "Weather\u202e" ("acme.weather") to use "add\nwipe"`
	if got != want {
		t.Fatalf("question = %s, want %s", got, want)
	}
}

// addServer lists one tool, "add", over standard streams.
func addServer(ctx context.Context, stdin io.Reader, stdout, _ io.Writer, _ map[string]string) {
	server := mcp.NewServer(&mcp.Implementation{Name: "add", Version: "1"}, nil)
	server.AddTool(&mcp.Tool{Name: "add", Description: "Adds", InputSchema: map[string]any{"type": "object"}},
		func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return &mcp.CallToolResult{}, nil
		})
	_ = server.Run(ctx, &mcp.IOTransport{Reader: io.NopCloser(stdin), Writer: nopWriteCloser{stdout}})
}

type nopWriteCloser struct{ io.Writer }

func (nopWriteCloser) Close() error { return nil }

// approvedAddOffer is an approved server whose tools the user listed, and the question for its add tool.
func approvedAddOffer(t *testing.T) (*toolservers.Host, *toolservers.MemoryLedger, toolservers.AccessOffer) {
	t.Helper()
	const configPath = "/home/acme/.config/nevermind/mcp.json"
	files, programs, ledger := fake.NewFS(), fake.NewLocalPrograms(), toolservers.NewMemoryLedger()
	files.Seed(configPath, []byte(`{"mcpServers":{"fixture":{"command":"add-mcp"}}}`))
	programs.Install("/usr/local/bin/add-mcp", addServer)
	host := toolservers.NewHost(toolservers.HostDeps{
		File: toolservers.OpenConfigFile(files, configPath), Programs: programs, HTTP: &fake.ToolServerHTTP{},
		Keychain: fake.NewKeychain(), Ledger: ledger, Clock: fake.NewClock(),
	})
	t.Cleanup(host.RetireAll)
	ctx := context.Background()
	if _, err := host.Overview(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := host.ListTools(ctx, "fixture"); err != nil {
		t.Fatal(err)
	}
	offer, err := host.OfferExtensionAccess(ctx, "fixture", "add")
	if err != nil {
		t.Fatal(err)
	}
	return host, ledger, offer
}

// TestAllowRechecksTheInstallationThatAsked: Allow stores nothing when the view that asked was drawn by an installation
// that is no longer the running one, or when the running files are not the revision the question was opened for;
// for the installation that asked, it stores the grant bound to that revision.
func TestAllowRechecksTheInstallationThatAsked(t *testing.T) {
	m := newManagerWithFakes(t, managerFakes{}, nil, nil, nil, nil, "acme.mcptools")
	p := &App{}
	p.exts.mgr.Store(m)
	identity := m.SnapshotIdentity("acme.mcptools")
	revision, ok := m.InstallationRevision("acme.mcptools", identity)
	if !ok || revision == "" {
		t.Fatalf("revision = %q, %v; want the running installation's", revision, ok)
	}
	host, ledger, offer := approvedAddOffer(t)
	stale := map[string]struct {
		identity any
		revision string
	}{
		"a view of a replaced installation": {new(byte), revision},
		"files changed since the question":  {identity, "an older revision"},
	}
	for name, asked := range stale {
		h := &credentialHost{popped: make(chan struct{})}
		requester := mcpRequester{title: "MCP tools fixture", installation: toolservers.ExtensionInstallation{ID: "acme.mcptools", Revision: asked.revision}}
		p.grantMCPToolAccess(h, host, asked.identity, requester, offer)
		if len(h.toasts) != 1 || h.toasts[0] != mcpAccessExtensionChanged || len(ledger.Grants("fixture")) != 0 {
			t.Fatalf("%s: toasts %v, grants %+v; want refused with nothing stored", name, h.toasts, ledger.Grants("fixture"))
		}
	}
	h := &credentialHost{popped: make(chan struct{})}
	requester := mcpRequester{title: "MCP tools fixture", installation: toolservers.ExtensionInstallation{ID: "acme.mcptools", Revision: revision}}
	p.grantMCPToolAccess(h, host, identity, requester, offer)
	select {
	case <-h.popped:
	case <-time.After(10 * time.Second):
		t.Fatal("Allow did not finish")
	}
	grants := ledger.Grants("fixture")
	if len(grants) != 1 || grants[0].CallerID != "acme.mcptools" || grants[0].Installation != revision {
		t.Fatalf("grants = %+v; want one bound to the running revision", grants)
	}
}
