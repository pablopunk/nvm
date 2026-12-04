package app

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/pablopunk/nvm/native/internal/design/golden"
	"github.com/pablopunk/nvm/native/internal/ext/services"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/fixtures/oauthmcp"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// goldenOAuthServers are two remote servers that ask for OAuth: linear, never signed in, and notion, signed in.
const goldenOAuthServers = `{"mcpServers":{
  "linear":{"type":"http","url":"https://mcp.linear.app/mcp"},
  "notion":{"type":"http","url":"https://mcp.notion.com/mcp"}
}}`

// fakeServersTransport sends each request to the fake that owns its URL.
type fakeServersTransport []*oauthmcp.Server

func (servers fakeServersTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	for _, server := range servers {
		if server.Owns(req.URL.String()) {
			return server.Transport().RoundTrip(req)
		}
	}
	return nil, errors.New("no fake server owns " + req.URL.Host)
}

type fakeBrowser struct{ servers fakeServersTransport }

func (b fakeBrowser) OpenSignInPage(_ context.Context, url string) error {
	for _, server := range b.servers {
		if server.Owns(url) {
			return server.Browse(url)
		}
	}
	return errors.New("no fake server owns the sign-in page")
}

// goldenSignInServers is a host where linear asked for a sign-in on its first start and notion was signed in through
// the browser and started.
func goldenSignInServers(t *testing.T) *services.ToolServersPort {
	t.Helper()
	servers := fakeServersTransport{
		oauthmcp.New(oauthmcp.Options{PublicOrigin: "https://mcp.linear.app"}),
		oauthmcp.New(oauthmcp.Options{PublicOrigin: "https://mcp.notion.com"}),
	}
	for _, server := range servers {
		t.Cleanup(server.Close)
	}
	files := fake.NewFS()
	files.Seed(goldenMCPConfigPath, []byte(goldenOAuthServers))
	host := toolservers.NewHost(toolservers.HostDeps{
		File: toolservers.OpenConfigFile(files, goldenMCPConfigPath), Programs: fake.NewLocalPrograms(),
		HTTP: &fake.ToolServerHTTP{Transport: servers}, Keychain: fake.NewKeychain(), Ledger: toolservers.NewMemoryLedger(),
		Clock: fake.NewClock(), Browser: fakeBrowser{servers: servers},
	})
	t.Cleanup(host.RetireAll)
	ctx := context.Background()
	if _, err := host.Overview(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := host.ListTools(ctx, "linear"); !errors.Is(err, toolservers.ErrNeedsSignIn) {
		t.Fatalf("linear start = %v; want ErrNeedsSignIn", err)
	}
	if err := host.SignIn(ctx, toolservers.SignInFromMCPServers, "notion", planOf(t, host, "notion")); err != nil {
		t.Fatal(err)
	}
	if _, err := host.ListTools(ctx, "notion"); err != nil {
		t.Fatal(err)
	}
	if _, err := host.Overview(ctx); err != nil {
		t.Fatal(err)
	}
	return &services.ToolServersPort{Host: host}
}

// TestMCPServersSignInGoldens renders remote servers that sign in: the list with one needing a sign-in and one signed
// in and ready, then the action menus of each: Sign In first, and Sign In Again with Sign Out.
func TestMCPServersSignInGoldens(t *testing.T) {
	p := openMCPServersOver(t, goldenSignInServers(t))
	golden.AssertMatrix(t, "mcp-servers-sign-in", p.View, paletteGoldens)

	p = openMCPServersOver(t, goldenSignInServers(t))
	p.Choose(0)
	p.OpenActionMenu(0)
	golden.AssertMatrix(t, "mcp-servers-sign-in-actions", p.View, paletteGoldens)

	p = openMCPServersOver(t, goldenSignInServers(t))
	p.Choose(1)
	p.OpenActionMenu(1)
	golden.AssertMatrix(t, "mcp-servers-signed-in-actions", p.View, paletteGoldens)
}
