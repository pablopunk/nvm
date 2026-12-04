package toolservers

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/pablopunk/nvm/native/internal/fixtures/oauthmcp"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// oauthHarness is a host whose one server, "remote", is the oauthfake MCP server behind its own authorization server,
// approved, with a URL opener that follows the authorization page like a browser that approves at once.
type oauthHarness struct {
	*hostHarness
	fake   *oauthmcp.Server
	opener *browsingOpener
}

func newOAuthHarness(t *testing.T, opts oauthmcp.Options) *oauthHarness {
	t.Helper()
	server := oauthmcp.New(opts)
	t.Cleanup(server.Close)
	h := newHostHarness(t, remoteConfig(server.MCPURL))
	h.host.deps.HTTP = &fake.ToolServerHTTP{Transport: server.Client().Transport}
	h.host.deps.Asker = &allowAll{}
	opener := &browsingOpener{fake: server}
	h.host.deps.Browser = opener
	h.host.deps.PlaintextLoopbackSignIn = true
	h.approve("remote")
	return &oauthHarness{hostHarness: h, fake: server, opener: opener}
}

func remoteConfig(url string) string {
	return `{"mcpServers": {"remote": {"type": "http", "url": "` + url + `"}}}`
}

// browsingOpener records each URL it is asked to open and then browses it, unless before stops it.
type browsingOpener struct {
	fake   *oauthmcp.Server
	mu     sync.Mutex
	urls   []string
	before func(url string) error
}

func (o *browsingOpener) OpenSignInPage(_ context.Context, url string) error {
	o.mu.Lock()
	o.urls = append(o.urls, url)
	before := o.before
	o.mu.Unlock()
	if before != nil {
		if err := before(url); err != nil {
			return err
		}
	}
	return o.fake.Browse(url)
}

func (o *browsingOpener) opened() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string(nil), o.urls...)
}

// signIn signs in from MCP Servers with the plan the list shows now.
func (h *oauthHarness) signIn() error {
	return h.host.SignIn(context.Background(), SignInFromMCPServers, "remote", h.token("remote"))
}

func (h *oauthHarness) mustSignIn() {
	h.t.Helper()
	if err := h.signIn(); err != nil {
		h.t.Fatalf("SignIn = %v", err)
	}
}

// overview is the list row of "remote".
func (h *oauthHarness) overview() ServerOverview {
	h.t.Helper()
	overviews, err := h.host.Overview(context.Background())
	if err != nil || len(overviews) != 1 {
		h.t.Fatalf("Overview = %+v, %v", overviews, err)
	}
	return overviews[0]
}

// call runs one tool of "remote" as an interactive chat that allows it.
func (h *oauthHarness) call(tool string) (ToolResult, error) {
	caller := Caller{Kind: CallerChat, ChatID: "c1", UserPresent: true}
	return h.host.Invoke(context.Background(), caller, ToolRef{ServerID: "remote", Tool: tool}, json.RawMessage(`{}`))
}

// storedSession is the sign-in the keychain holds for "remote", and its revision.
func (h *oauthHarness) storedSession() (oauthSession, string, error) {
	return readOAuthSession(h.keychain, "remote")
}

// oauthBindings are the ledger's sign-in bindings of "remote".
func (h *oauthHarness) oauthBindings() []CredentialBinding {
	var found []CredentialBinding
	for _, binding := range h.ledger.CredentialBindings("remote") {
		if binding.Reference == oauthSessionReference {
			found = append(found, binding)
		}
	}
	return found
}

func containsAny(text string, values ...string) bool {
	for _, value := range values {
		if value != "" && strings.Contains(text, value) {
			return true
		}
	}
	return false
}

// lease is the sign-in lease "remote" has now, as a start would take it.
func (h *oauthHarness) lease() oauthLease {
	h.t.Helper()
	_, revision, err := h.storedSession()
	if err != nil {
		h.t.Fatal(err)
	}
	return oauthLease{revision: revision, epoch: h.ledger.CredentialEpoch("remote").Epoch, target: h.fake.MCPURL}
}
