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

// TestSignInDiscoversRegistersAndBindsTokensToThePlan: a server that answers 401 needs a sign-in; signing in from MCP
// Servers discovers its service, registers Nevermind, opens the authorization page with PKCE (S256), state and the
// resource indicator, and stores the tokens in the keychain bound to the plan's fingerprint and the Authorization
// header; the server then starts with the token.
func TestSignInDiscoversRegistersAndBindsTokensToThePlan(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{ExpiresIn: 3600})
	if _, err := h.host.ListTools(context.Background(), "remote"); !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("first start = %v; want ErrNeedsSignIn", err)
	}
	if row := h.overview(); row.Status != StatusNeedsSignIn || row.SignIn != SignInNeeded {
		t.Fatalf("row = %+v; want needs sign-in", row)
	}
	if _, err := h.host.ListTools(context.Background(), "remote"); !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("second start = %v; want ErrNeedsSignIn before any request", err)
	}
	h.mustSignIn()

	opened := h.opener.opened()
	if len(opened) != 1 {
		t.Fatalf("opened = %v; want the authorization page once", opened)
	}
	query := mustQuery(t, opened[0])
	if query.Get("code_challenge_method") != "S256" || len(query.Get("code_challenge")) != 43 || query.Get("state") == "" ||
		query.Get("resource") != h.fake.MCPURL || !strings.HasPrefix(query.Get("redirect_uri"), "http://127.0.0.1:") ||
		!strings.Contains(query.Get("scope"), "tools:read") || !strings.Contains(query.Get("scope"), "offline_access") {
		t.Fatalf("authorization request = %v", query)
	}
	session, revision, err := h.storedSession()
	if err != nil || session.Resource != h.fake.MCPURL || session.RefreshToken == "" || revision == "" {
		t.Fatalf("stored session = %+v (%q), %v", session, revision, err)
	}
	bindings := h.oauthBindings()
	if len(bindings) != 1 || bindings[0].Fingerprint != h.plan("remote").Fingerprint() || bindings[0].Sink != oauthSink || bindings[0].Revision != revision {
		t.Fatalf("bindings = %+v; want one bound to the plan and the Authorization header", bindings)
	}
	if row := h.overview(); row.SignIn != SignInSignedIn || row.Status != StatusIdle {
		t.Fatalf("row after sign-in = %+v", row)
	}
	tools, err := h.host.ListTools(context.Background(), "remote")
	if err != nil || len(tools) != 3 {
		t.Fatalf("tools = %+v, %v", tools, err)
	}
	if got := h.fake.LastAuthorization(); got != "Bearer "+session.AccessToken {
		t.Fatalf("server saw %q; want the stored access token", got)
	}
}

func mustQuery(t *testing.T, raw string) url.Values {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed.Query()
}

// TestSignInStartsOnlyFromMCPServers: a chat, the AI's management tools, an extension, a follow-up or a background run
// cannot start a sign-in; nothing is opened or stored.
func TestSignInStartsOnlyFromMCPServers(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	for _, origin := range []SignInOrigin{"", "chat", "ai", "extension", "follow-up", "background"} {
		if err := h.host.SignIn(context.Background(), origin, "remote", h.token("remote")); !errors.Is(err, ErrSignInNeedsUser) {
			t.Errorf("origin %q = %v; want ErrSignInNeedsUser", origin, err)
		}
	}
	if opened := h.opener.opened(); len(opened) != 0 {
		t.Fatalf("opened = %v", opened)
	}
	if _, _, err := h.storedSession(); err == nil {
		t.Fatal("a refused sign-in stored a session")
	}
}

// TestSignInRefusesAnAnswerFromAnotherIssuer: an iss that is not the metadata's issuer exactly (another one, or the
// same with a trailing slash) is refused before any token request, and nothing is stored.
func TestSignInRefusesAnAnswerFromAnotherIssuer(t *testing.T) {
	for name, tamper := range map[string]func(*oauthmcp.Server){
		"issuer": func(s *oauthmcp.Server) { s.TamperIssuer = true },
		"slash":  func(s *oauthmcp.Server) { s.TamperIssuerSlash = true },
	} {
		t.Run(name, func(t *testing.T) {
			h := newOAuthHarness(t, oauthmcp.Options{SendIssuer: true})
			tamper(h.fake)
			if err := h.signIn(); !errors.Is(err, ErrSignInStateCheck) {
				t.Fatalf("SignIn = %v; want ErrSignInStateCheck", err)
			}
			if h.fake.TokenRequests() != 0 {
				t.Fatalf("%d token requests went out", h.fake.TokenRequests())
			}
			if _, _, err := h.storedSession(); err == nil || len(h.oauthBindings()) != 0 {
				t.Fatal("a refused answer stored a sign-in")
			}
		})
	}
}

// TestSignInWithoutIssKeepsTheTokenEndpointOnTheIssuersOrigin: a service that sends no iss is accepted only while its
// token endpoint is on its issuer's own origin; otherwise no token request goes out.
func TestSignInWithoutIssKeepsTheTokenEndpointOnTheIssuersOrigin(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.fake.TokenAt = "http://127.0.0.2:9/token"
	if err := h.signIn(); !errors.Is(err, ErrSignInStateCheck) || h.fake.TokenRequests() != 0 {
		t.Fatalf("SignIn = %v with %d token requests; want a refusal before any", err, h.fake.TokenRequests())
	}
}

// TestSignInWaitsOutARedirectWithAnotherState: a redirect that is not this sign-in's never completes it: the sign-in
// keeps waiting until it ends, and nothing is exchanged or stored.
func TestSignInWaitsOutARedirectWithAnotherState(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.fake.TamperState = true
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if err := h.host.SignIn(ctx, SignInFromMCPServers, "remote", h.token("remote")); !errors.Is(err, ErrSignInCancelled) {
		t.Fatalf("SignIn = %v; want it still waiting until cancelled", err)
	}
	if h.fake.TokenRequests() != 0 {
		t.Fatal("a forged redirect was exchanged")
	}
	if _, _, err := h.storedSession(); err == nil {
		t.Fatal("a forged redirect stored a sign-in")
	}
}

// TestSignInRefusesAServiceWithoutPKCE: a service that does not offer S256 is refused before the browser opens.
func TestSignInRefusesAServiceWithoutPKCE(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.fake.NoS256 = true
	if err := h.signIn(); !errors.Is(err, ErrSignInUnsupported) || len(h.opener.opened()) != 0 {
		t.Fatalf("SignIn = %v, opened %v", err, h.opener.opened())
	}
}

// TestSignInBindsTheTokenToTheExactTargetWhateverTheMetadataSays: metadata naming another resource is not believed;
// the authorization request and the token stay bound to the server's own URL.
func TestSignInBindsTheTokenToTheExactTargetWhateverTheMetadataSays(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.fake.TamperResource = true
	h.mustSignIn()
	if query := mustQuery(t, h.opener.opened()[0]); query.Get("resource") != h.fake.MCPURL {
		t.Fatalf("resource = %q; want the exact target", query.Get("resource"))
	}
	if session, _, _ := h.storedSession(); session.Resource != h.fake.MCPURL {
		t.Fatalf("session resource = %q", session.Resource)
	}
}

// TestSignInStoresNothingWhenTheServerChangedMeanwhile: an edit while the browser is open refuses the tokens.
func TestSignInStoresNothingWhenTheServerChangedMeanwhile(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.opener.before = func(string) error {
		h.files.Seed(testConfigPath, []byte(strings.Replace(remoteConfig(h.fake.MCPURL), `"type": "http",`, `"type": "http", "timeout": 5,`, 1)))
		return nil
	}
	if err := h.signIn(); !errors.Is(err, ErrChangedDuringEntry) {
		t.Fatalf("SignIn = %v; want ErrChangedDuringEntry", err)
	}
	if _, _, err := h.storedSession(); err == nil {
		t.Fatal("tokens for a changed server were stored")
	}
}

// TestSignInNeedsAClientIDWhenTheServiceDoesNotRegisterApps: without registration the user sets a client ID in the
// masked prompt, and the next sign-in uses it.
func TestSignInNeedsAClientIDWhenTheServiceDoesNotRegisterApps(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{NoRegistration: true, PresetClientID: "preset-client"})
	if err := h.signIn(); !errors.Is(err, ErrNeedsClientID) {
		t.Fatalf("SignIn = %v; want ErrNeedsClientID", err)
	}
	if row := h.overview(); !row.NeedsClientID || row.Status != StatusNeedsSignIn {
		t.Fatalf("row = %+v; want needs sign-in with a client ID", row)
	}
	if err := h.host.StoreOAuthClientID(context.Background(), "remote", h.token("remote"), []byte(" preset-client ")); err != nil {
		t.Fatal(err)
	}
	h.mustSignIn()
	if query := mustQuery(t, h.opener.opened()[0]); query.Get("client_id") != "preset-client" {
		t.Fatalf("client_id = %q", query.Get("client_id"))
	}
}

// TestSignInIsOnlyForRemoteServersWithoutTheirOwnAuthorization: a server that sets its own Authorization header, or a
// local program, never signs in.
func TestSignInIsOnlyForRemoteServersWithoutTheirOwnAuthorization(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.files.Seed(testConfigPath, []byte(`{"mcpServers": {"remote": {"type": "http", "url": "`+h.fake.MCPURL+`",
		"headers": {"Authorization": "Bearer ${secret:key}"}}}}`))
	h.approve("remote")
	if err := h.signIn(); !errors.Is(err, ErrSignInUnsupported) {
		t.Fatalf("SignIn = %v; want ErrSignInUnsupported", err)
	}
}

// TestTheAnswerNeedsThisSignInsStateAndACode: only a redirect with this sign-in's state belongs to it, and an answer
// with an error or without a code is refused.
func TestTheAnswerNeedsThisSignInsStateAndACode(t *testing.T) {
	belongs := belongsToSignIn("expected")
	if belongs(url.Values{"state": {"forged"}}) || belongs(url.Values{}) || !belongs(url.Values{"state": {"expected"}}) {
		t.Fatal("state matching is wrong")
	}
	meta := &oauthex.AuthServerMeta{Issuer: "https://auth.example.com", AuthorizationEndpoint: "https://auth.example.com/a", TokenEndpoint: "https://auth.example.com/t"}
	for name, answer := range map[string]url.Values{
		"error":   {"state": {"expected"}, "error": {"access_denied"}},
		"no code": {"state": {"expected"}},
	} {
		if checkSignInAnswer(answer, meta) == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := checkSignInAnswer(url.Values{"code": {"c"}}, meta); err != nil {
		t.Fatalf("a good answer = %v", err)
	}
}
