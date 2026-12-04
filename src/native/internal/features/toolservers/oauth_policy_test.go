package toolservers

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/fixtures/oauthmcp"
)

// TestAPublicServersSignInPageMayNotBeOnThisComputer: a public server whose metadata puts its authorization page on
// loopback never opens the browser.
func TestAPublicServersSignInPageMayNotBeOnThisComputer(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{PublicOrigin: "https://mcp.example.com"})
	h.fake.AuthorizeAt = "http://127.0.0.1:9/authorize"
	if err := h.signIn(); !errors.Is(err, ErrSignInUnsupported) || len(h.opener.opened()) != 0 {
		t.Fatalf("SignIn = %v, opened %v; want a refusal before the browser", err, h.opener.opened())
	}
}

// TestPlainHTTPSignInNeedsTheTestCapability: a loopback server's plain-http sign-in service is refused unless plain
// loopback http is the host's explicit capability, whatever the server's own address.
func TestPlainHTTPSignInNeedsTheTestCapability(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.host.deps.PlaintextLoopbackSignIn = false
	if err := h.signIn(); !errors.Is(err, ErrSignInUnsupported) || len(h.opener.opened()) != 0 {
		t.Fatalf("SignIn = %v, opened %v; want a refusal before the browser", err, h.opener.opened())
	}
}

// TestATokenLentBeforeARefreshIsScrubbedToo: after a refresh, a server that echoes the first token it was lent shows it
// redacted.
func TestATokenLentBeforeARefreshIsScrubbedToo(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{ExpiresIn: 120})
	h.mustSignIn()
	first, _, _ := h.storedSession()
	if _, err := h.call("whoami"); err != nil {
		t.Fatal(err)
	}
	h.advance(2 * time.Minute)
	result, err := h.call("leak-first")
	if second, _, _ := h.storedSession(); second.AccessToken == first.AccessToken {
		t.Fatal("the token was not refreshed")
	}
	if err != nil || strings.Contains(string(result.Content), first.AccessToken) || !strings.Contains(string(result.Content), redactedMark) {
		t.Fatalf("content = %s, %v; want the first token redacted", result.Content, err)
	}
}

// TestA401AfterAForcedRefreshNeedsASignIn: a server that refuses the refreshed token too needs a sign-in; it is not
// refreshed again.
func TestA401AfterAForcedRefreshNeedsASignIn(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.mustSignIn()
	if _, err := h.call("whoami"); err != nil {
		t.Fatal(err)
	}
	h.fake.RejectAll = true
	for range 3 {
		_, _ = h.call("whoami")
		h.advance(time.Minute)
	}
	if h.fake.Refreshes() != 1 {
		t.Fatalf("refreshes = %d; want exactly one forced refresh", h.fake.Refreshes())
	}
	if row := h.overview(); row.Status != StatusNeedsSignIn {
		t.Fatalf("row = %+v; want needs sign-in", row)
	}
}

// TestABusySignInServiceKeepsTheSignIn: a refresh refused with 503 keeps the session; the still-valid token keeps
// working, refreshes back off, and an expired one fails transiently instead of asking for a sign-in.
func TestABusySignInServiceKeepsTheSignIn(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{ExpiresIn: 120})
	h.mustSignIn()
	h.fake.RefreshStatus = 503
	h.advance(100 * time.Second)
	if _, err := h.call("whoami"); err != nil {
		t.Fatalf("call with a still-valid token = %v", err)
	}
	if _, err := h.call("whoami"); err != nil || h.fake.Refreshes() != 1 {
		t.Fatalf("second call = %v after %d refreshes; want the backoff to hold the next refresh", err, h.fake.Refreshes())
	}
	h.advance(time.Minute)
	if _, err := h.host.Start(context.Background(), "remote"); !errors.Is(err, ErrSignInServiceUnavailable) {
		t.Fatalf("start with an expired token = %v; want a transient failure", err)
	}
	if row := h.overview(); row.Status == StatusNeedsSignIn {
		t.Fatal("a busy service made the server need a sign-in")
	}
	if _, _, err := h.storedSession(); err != nil {
		t.Fatalf("the session was dropped: %v", err)
	}
}

// TestShortLivedTokensRefreshAQuarterOfTheirLifetimeEarly: a 20-second token is lent for 15 seconds before it is
// refreshed, not refreshed on every request.
func TestShortLivedTokensRefreshAQuarterOfTheirLifetimeEarly(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{ExpiresIn: 20})
	h.mustSignIn()
	h.advance(10 * time.Second)
	if _, err := h.call("whoami"); err != nil || h.fake.Refreshes() != 0 {
		t.Fatalf("call at 10s = %v after %d refreshes; want none", err, h.fake.Refreshes())
	}
	h.advance(6 * time.Second)
	if _, err := h.call("whoami"); err != nil || h.fake.Refreshes() != 1 {
		t.Fatalf("call at 16s = %v after %d refreshes; want one", err, h.fake.Refreshes())
	}
}

// TestATokenWithoutRefreshIsLentUntilItExpires: without a refresh token the bearer is used while valid, then the server
// needs a sign-in.
func TestATokenWithoutRefreshIsLentUntilItExpires(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{ExpiresIn: 120, NoRefresh: true})
	h.mustSignIn()
	h.advance(100 * time.Second)
	if _, err := h.call("whoami"); err != nil {
		t.Fatalf("call at 100s = %v", err)
	}
	h.advance(30 * time.Second)
	if _, err := h.host.Start(context.Background(), "remote"); !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("start after expiry = %v", err)
	}
}

// TestARegistrationThatDoesNotKeepTheRedirectIsRefused: a registration answer naming another port or path, or an
// authentication method the host does not support, stops the sign-in before the browser opens.
func TestARegistrationThatDoesNotKeepTheRedirectIsRefused(t *testing.T) {
	for name, tamper := range map[string]func(*oauthmcp.Server){
		"port": func(s *oauthmcp.Server) {
			s.RegisteredRedirect = func(uri string) string { return strings.Replace(uri, "127.0.0.1:", "127.0.0.1:1", 1) }
		},
		"path":   func(s *oauthmcp.Server) { s.RegisteredRedirect = func(uri string) string { return uri + "/other" } },
		"method": func(s *oauthmcp.Server) { s.RegisteredAuthMethod = "private_key_jwt" },
	} {
		t.Run(name, func(t *testing.T) {
			h := newOAuthHarness(t, oauthmcp.Options{})
			tamper(h.fake)
			if err := h.signIn(); !errors.Is(err, ErrSignInRefused) || len(h.opener.opened()) != 0 {
				t.Fatalf("SignIn = %v, opened %v", err, h.opener.opened())
			}
		})
	}
}

// TestSignInErrorsCarryNoServerText: metadata holding a credential-looking value yields host text only.
func TestSignInErrorsCarryNoServerText(t *testing.T) {
	const sentinel = "SENTINEL-sk-live-123"
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.fake.MetadataIssuer = "http://127.0.0.1:1/" + sentinel
	err := h.signIn()
	if err == nil || strings.Contains(err.Error(), sentinel) || strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("SignIn = %v; want fixed host text", err)
	}
}
