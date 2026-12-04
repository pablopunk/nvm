package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
	"github.com/pablopunk/nvm/native/internal/fixtures/oauthmcp"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// signInHost is a search.Host that hands each toast to the test as it comes, from whichever goroutine shows it.
type signInHost struct {
	recordingHost
	toasted chan string
}

func (h *signInHost) Toast(message string) { h.toasted <- message }

type browsingShell struct{ opened chan string }

func (b browsingShell) OpenSignInPage(_ context.Context, url string) error {
	b.opened <- url
	return oauthmcp.Browse(url)
}

// appWithOAuthServer is an app whose MCP servers host has one remote server, the fake OAuth server, approved.
func appWithOAuthServer(t *testing.T) (*App, *toolservers.Host, browsingShell) {
	t.Helper()
	server := oauthmcp.New(oauthmcp.Options{})
	t.Cleanup(server.Close)
	files := fake.NewFS()
	files.Seed(goldenMCPConfigPath, []byte(`{"mcpServers":{"remote":{"type":"http","url":"`+server.MCPURL+`"}}}`))
	shell := browsingShell{opened: make(chan string, 1)}
	host := toolservers.NewHost(toolservers.HostDeps{
		File: toolservers.OpenConfigFile(files, goldenMCPConfigPath), Programs: fake.NewLocalPrograms(),
		HTTP: &fake.ToolServerHTTP{Transport: server.Client().Transport}, Keychain: fake.NewKeychain(),
		Ledger: toolservers.NewMemoryLedger(), Clock: fake.NewClock(), Browser: shell, PlaintextLoopbackSignIn: true,
	})
	t.Cleanup(host.RetireAll)
	p := &App{}
	p.toolServers.once.Do(func() {})
	p.toolServers.host.Store(host)
	return p, host, shell
}

func signInAction(t *testing.T, host *toolservers.Host) api.ToolServerCredential {
	t.Helper()
	return api.ToolServerCredential{Server: "remote", Kind: api.ToolServerCredentialOAuth, Name: "session", Plan: planOf(t, host, "remote")}
}

// TestSignInActionOfMCPServersSignsInThroughTheBrowser: the built-in's sign-in action opens the browser and reports the
// outcome; the server is then signed in.
func TestSignInActionOfMCPServersSignsInThroughTheBrowser(t *testing.T) {
	p, host, shell := appWithOAuthServer(t)
	h := &signInHost{toasted: make(chan string, 4)}
	p.askToolServerCredential(h, "nevermind.mcp-servers", signInAction(t, host))
	for _, want := range []string{"in your browser", "Signed in to remote"} {
		select {
		case toast := <-h.toasted:
			if !strings.Contains(toast, want) {
				t.Fatalf("toast %q; want %q", toast, want)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("no toast saying %q", want)
		}
	}
	if opened := <-shell.opened; !strings.Contains(opened, "code_challenge_method=S256") {
		t.Fatalf("opened %q", opened)
	}
	overviews, _ := host.Overview(context.Background())
	if overviews[0].SignIn != toolservers.SignInSignedIn {
		t.Fatalf("row = %+v; want signed in", overviews[0])
	}
}

// TestSignInActionIsRefusedToFolderExtensions: only a built-in may declare the host-owned sign-in; nothing opens.
func TestSignInActionIsRefusedToFolderExtensions(t *testing.T) {
	p, host, shell := appWithOAuthServer(t)
	h := &signInHost{toasted: make(chan string, 1)}
	p.askToolServerCredential(h, "acme.mcp-helper", signInAction(t, host))
	if toast := <-h.toasted; toast != toolServerBuiltInOnly {
		t.Fatalf("toast = %q", toast)
	}
	select {
	case opened := <-shell.opened:
		t.Fatalf("a folder extension opened %q", opened)
	case <-time.After(100 * time.Millisecond):
	}
}
