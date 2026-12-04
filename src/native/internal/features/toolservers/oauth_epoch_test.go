package toolservers

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"github.com/pablopunk/nvm/native/internal/fixtures/oauthmcp"
)

// TestASignInInFlightIsRefusedAfterTheEpochMoved: a re-approval, or a timeout edit and its restore, while the browser
// sign-in is in flight moves the credential epoch, so the attempt stores nothing.
func TestASignInInFlightIsRefusedAfterTheEpochMoved(t *testing.T) {
	for name, change := range map[string]func(h *oauthHarness){
		"re-approval": func(h *oauthHarness) { h.approve("remote") },
		"timeout restored": func(h *oauthHarness) {
			original := remoteConfig(h.fake.MCPURL)
			h.files.Seed(testConfigPath, []byte(strings.Replace(original, `"type": "http",`, `"type": "http", "timeout": 5,`, 1)))
			h.host.RecordHandEdits(context.Background())
			h.files.Seed(testConfigPath, []byte(original))
			h.host.RecordHandEdits(context.Background())
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newOAuthHarness(t, oauthmcp.Options{})
			held, release := holdTokens(h.fake, "authorization_code")
			done := signInAsync(h)
			<-held
			change(h)
			release()
			if err := <-done; !errors.Is(err, ErrChangedDuringEntry) {
				t.Fatalf("SignIn = %v; want the attempt refused", err)
			}
			if _, _, err := h.storedSession(); err == nil || len(h.oauthBindings()) != 0 {
				t.Fatal("an attempt of an older epoch stored its tokens")
			}
		})
	}
}

// TestARunningServerLosesItsLeaseWhenTheEpochMoves: after a timeout edit the host sees, the running generation's next
// request is refused before it lends the token.
func TestARunningServerLosesItsLeaseWhenTheEpochMoves(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.mustSignIn()
	started, err := h.host.Start(context.Background(), "remote")
	if err != nil {
		t.Fatal(err)
	}
	h.files.Seed(testConfigPath, []byte(strings.Replace(remoteConfig(h.fake.MCPURL), `"type": "http",`, `"type": "http", "timeout": 5,`, 1)))
	h.host.RecordHandEdits(context.Background())
	if _, err := h.host.oauthAuthorization(started.generation, false); !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("lending to the stale generation = %v; want ErrNeedsSignIn", err)
	}
}

// TestRefusalsAreKeyedByTheBearer: a 401 for a token that is no longer the stored one is ignored, and after a forced
// refresh whose token the server then accepted, a later refusal gets a forced refresh again instead of a sign-in.
func TestRefusalsAreKeyedByTheBearer(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.mustSignIn()
	started, err := h.host.Start(context.Background(), "remote")
	if err != nil {
		t.Fatal(err)
	}
	refuseAndRecover := func() oauthSession {
		refused, _, _ := h.storedSession()
		h.host.recordUnauthorized(started.generation, signInChallenge{}, refused.authorization())
		recovered, err := h.host.currentOAuthSession(context.Background(), "remote", h.lease(), false)
		if err != nil {
			t.Fatalf("forced refresh = %v", err)
		}
		return recovered
	}
	first, _, _ := h.storedSession()
	second := refuseAndRecover()
	h.host.bearerAccepted("remote", second.authorization())
	refuseAndRecover()
	if h.fake.Refreshes() != 2 {
		t.Fatalf("refreshes = %d; want a forced refresh for each refusal", h.fake.Refreshes())
	}
	if row := h.overview(); row.Status == StatusNeedsSignIn {
		t.Fatal("a recovered server was made to need a sign-in")
	}
	h.host.recordUnauthorized(started.generation, signInChallenge{}, first.authorization())
	current, _, _ := h.storedSession()
	if h.host.bearerRejected("remote", current.AccessToken) {
		t.Fatal("a refusal of an old token marked the current one refused")
	}
}

// TestEveryTokenLentIsScrubbedAfterManyRefreshes: more than a thousand refreshes later, a server echoing the first
// token it accepted shows it redacted.
func TestEveryTokenLentIsScrubbedAfterManyRefreshes(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.mustSignIn()
	first, _, _ := h.storedSession()
	if _, err := h.call("whoami"); err != nil {
		t.Fatal(err)
	}
	lease := h.lease()
	for range 1100 {
		session, _, err := h.storedSession()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := h.host.refreshOAuthSession(context.Background(), "remote", lease, session, false); err != nil {
			t.Fatal(err)
		}
	}
	result, err := h.call("leak-first")
	if err != nil || strings.Contains(string(result.Content), first.AccessToken) {
		t.Fatalf("content = %s, %v; want the first token redacted", result.Content, err)
	}
}

// TestANormalBuildNeverUsesPlainHTTPAStoredSessionAllows: a session stored where plain loopback http was allowed is
// neither refreshed nor revoked over http by a build without that capability.
func TestANormalBuildNeverUsesPlainHTTPAStoredSessionAllows(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{ExpiresIn: 120})
	h.mustSignIn()
	h.host.deps.PlaintextLoopbackSignIn = false
	h.advance(2 * time.Minute)
	if _, err := h.host.Start(context.Background(), "remote"); err == nil {
		t.Fatal("an expired token was lent")
	}
	if h.fake.Refreshes() != 0 {
		t.Fatal("a normal build refreshed over plain http")
	}
	if err := h.host.SignOut(context.Background(), "remote"); err != nil {
		t.Fatal(err)
	}
	if len(h.fake.RevokedTokens()) != 0 {
		t.Fatal("a normal build revoked over plain http")
	}
	if _, _, err := h.storedSession(); err == nil {
		t.Fatal("sign-out kept the tokens")
	}
}

// TestIssuersMatchExactly: metadata naming the issuer with a trailing slash is refused, and an answer without iss from a
// path-qualified issuer is refused.
func TestIssuersMatchExactly(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.fake.MetadataIssuer = h.fake.URL + "/"
	if err := h.signIn(); !errors.Is(err, ErrSignInUnsupported) || len(h.opener.opened()) != 0 {
		t.Fatalf("SignIn = %v; want metadata of a slash-different issuer refused", err)
	}
	tenant := &oauthex.AuthServerMeta{Issuer: "https://auth.example.com/tenant", AuthorizationEndpoint: "https://auth.example.com/a", TokenEndpoint: "https://auth.example.com/t"}
	if err := checkSignInAnswer(url.Values{"code": {"c"}}, tenant); !errors.Is(err, ErrSignInStateCheck) {
		t.Fatalf("an answer without iss from a path issuer = %v", err)
	}
}

// TestARegistrationNamingASecretMethodNeedsASecret: a registration that names client_secret_post but returns no secret
// is refused; extra registered redirect URIs are ignored.
func TestARegistrationNamingASecretMethodNeedsASecret(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.fake.RegisteredAuthMethod = "client_secret_post"
	if err := h.signIn(); !errors.Is(err, ErrSignInRefused) || len(h.opener.opened()) != 0 {
		t.Fatalf("SignIn = %v", err)
	}
	extra := &oauthex.ClientRegistrationResponse{ClientRegistrationMetadata: oauthex.ClientRegistrationMetadata{
		RedirectURIs: []string{"http://127.0.0.1:9/other", "http://127.0.0.1:9/oauth/callback"},
	}}
	if err := checkRegistration(extra, "http://127.0.0.1:9/oauth/callback"); err != nil {
		t.Fatalf("extra redirect URIs = %v", err)
	}
}
