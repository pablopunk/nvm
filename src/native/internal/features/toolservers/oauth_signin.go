package toolservers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/oauthex"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// SignInOrigin is where a sign-in was asked for. Only the user's choice of a server's sign-in action in MCP Servers
// starts one: a chat, the AI's management tools, an extension, a follow-up or a background run never does, whatever a
// server, a model or a payload asks for.
type SignInOrigin string

// SignInFromMCPServers is the user choosing "Sign In" on a server row of MCP Servers.
const SignInFromMCPServers SignInOrigin = "mcp-servers"

// URLOpener opens a web address in the user's default browser, the intent platform.Shell.OpenURL serves. The host only
// opens the authorization page; it never drives the browser.
type URLOpener interface {
	OpenURL(url string) error
}

// SignIn signs the user in to a remote server that asks for OAuth, for the plan the row showed: it discovers the
// server's sign-in service, registers Nevermind with it when it allows that (or uses the client ID the user set), opens
// the authorization page in the browser with PKCE (S256), state and the resource indicator, waits on a loopback redirect
// for the answer, exchanges the code and stores the tokens bound to the plan under a new credential revision. When the
// server changed meanwhile, it stores nothing.
func (h *Host) SignIn(ctx context.Context, origin SignInOrigin, serverID, shownPlan string) error {
	if origin != SignInFromMCPServers {
		return ErrSignInNeedsUser
	}
	if h.deps.Browser == nil {
		return fmt.Errorf("%w: no browser to open", ErrSignInUnsupported)
	}
	plan, err := h.signInPlan(ctx, serverID, shownPlan)
	if err != nil {
		return err
	}
	ctx, done := h.beginSignIn(ctx, serverID)
	defer done()
	session, err := h.authorize(ctx, plan)
	if err != nil {
		return err
	}
	return h.storeSignIn(ctx, serverID, shownPlan, session)
}

// signInPlan is the shown plan of an approved HTTP server that does not set its own Authorization header.
func (h *Host) signInPlan(ctx context.Context, serverID, shownPlan string) (LaunchPlan, error) {
	plan, err := h.planMatching(ctx, serverID, shownPlan)
	if err != nil {
		return LaunchPlan{}, err
	}
	if !planTakesOAuth(plan) {
		return LaunchPlan{}, fmt.Errorf("%w: only remote servers without their own Authorization header sign in", ErrSignInUnsupported)
	}
	if err := checkLaunchApproval(h.deps.Ledger, plan); err != nil {
		return LaunchPlan{}, err
	}
	return plan, nil
}

// authorize runs the browser part of a sign-in and returns the tokens it got.
func (h *Host) authorize(ctx context.Context, plan LaunchPlan) (oauthSession, error) {
	service, err := h.discoverSignIn(ctx, plan, h.challengeFor(plan))
	if err != nil {
		return oauthSession{}, err
	}
	state, verifier := randomURLToken(), randomURLToken()
	receiver, err := platform.ListenLoopbackRedirect(loopbackCallbackPath, acceptSignInAnswer(state))
	if err != nil {
		return oauthSession{}, err
	}
	defer receiver.Close()
	session, err := h.signInClient(ctx, plan, service, receiver.URI())
	if err != nil {
		return oauthSession{}, err
	}
	if err := h.deps.Browser.OpenURL(authorizationURL(service, session.ClientID, receiver.URI(), state, verifier)); err != nil {
		return oauthSession{}, fmt.Errorf("cannot open the browser: %w", err)
	}
	answer, err := waitForSignInAnswer(ctx, receiver)
	if err != nil {
		return oauthSession{}, err
	}
	if err := checkAnswerIssuer(answer.Get("iss"), service.Meta); err != nil {
		return oauthSession{}, err
	}
	endpoints := h.signInEndpoints(plan.Target.Class)
	return exchangeCode(ctx, endpoints, session, answer.Get("code"), verifier, receiver.URI(), h.deps.Clock.Now())
}

// signInClient is the session a sign-in starts from: the endpoints, the resource and the client Nevermind signs in as,
// which is the client ID the user set or one the service registers now for this redirect URI.
func (h *Host) signInClient(ctx context.Context, plan LaunchPlan, service signInService, redirectURI string) (oauthSession, error) {
	session := oauthSession{
		Resource: service.Resource, Issuer: service.Meta.Issuer, TokenEndpoint: service.Meta.TokenEndpoint,
		RevocationEndpoint: service.Meta.RevocationEndpoint,
	}
	if clientID, ok := readOAuthClientID(h.deps.Keychain, plan.ServerID); ok {
		session.ClientID = clientID
		return session, nil
	}
	if service.Meta.RegistrationEndpoint == "" {
		h.recordSignInNeed(plan, "", signInChallenge{}, true)
		return oauthSession{}, ErrNeedsClientID
	}
	registered, err := oauthex.RegisterClient(ctx, service.Meta.RegistrationEndpoint, &oauthex.ClientRegistrationMetadata{
		RedirectURIs: []string{redirectURI}, TokenEndpointAuthMethod: "none", ApplicationType: "native",
		GrantTypes: []string{"authorization_code", "refresh_token"}, ResponseTypes: []string{"code"}, ClientName: clientDisplayName,
	}, platform.ToolServerSignInClient(h.deps.HTTP, plan.Target.Class))
	if err != nil {
		return oauthSession{}, registrationRefusal(err)
	}
	session.ClientID, session.ClientSecret = registered.ClientID, registered.ClientSecret
	session.ClientAuthBasic = registered.TokenEndpointAuthMethod == "client_secret_basic"
	return session, nil
}

// clientDisplayName is the name Nevermind registers under; the sign-in page shows it.
const clientDisplayName = "Nevermind"

// registrationRefusal keeps the RFC 7591 error code of a refused registration and drops the server's text.
func registrationRefusal(err error) error {
	var refused *oauthex.ClientRegistrationError
	if errors.As(err, &refused) {
		return fmt.Errorf("%w: registration %s", ErrSignInRefused, tokenErrorCode(refused.ErrorCode, 400))
	}
	return fmt.Errorf("%w: the service did not register Nevermind", ErrSignInRefused)
}

// authorizationURL is the authorization request (RFC 6749, PKCE RFC 7636, resource indicator RFC 8707), kept on the
// authorization endpoint's own query.
func authorizationURL(service signInService, clientID, redirectURI, state, verifier string) string {
	endpoint, _ := url.Parse(service.Meta.AuthorizationEndpoint)
	query := endpoint.Query()
	query.Set("response_type", "code")
	query.Set("client_id", clientID)
	query.Set("redirect_uri", redirectURI)
	query.Set("state", state)
	query.Set("code_challenge", pkceChallenge(verifier))
	query.Set("code_challenge_method", "S256")
	query.Set("resource", service.Resource)
	if len(service.Scopes) > 0 {
		query.Set("scope", strings.Join(service.Scopes, " "))
	}
	endpoint.RawQuery = query.Encode()
	return endpoint.String()
}

// randomURLToken is 32 random bytes, URL-safe: a state value or a PKCE verifier (43 characters, RFC 7636 section 4.1).
func randomURLToken() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// checkAnswerIssuer applies RFC 9207: a service that says it sends iss must send its own issuer, and an iss that came
// back must be that issuer either way, so an answer from another authorization server is refused.
func checkAnswerIssuer(issuer string, meta *oauthex.AuthServerMeta) error {
	switch {
	case issuer == "" && meta.AuthorizationResponseIssParameterSupported:
		return fmt.Errorf("%w: the answer did not name its issuer", ErrSignInStateCheck)
	case issuer != "" && strings.TrimSuffix(issuer, "/") != strings.TrimSuffix(meta.Issuer, "/"):
		return fmt.Errorf("%w: the answer came from another issuer", ErrSignInStateCheck)
	}
	return nil
}

// storeSignIn stores the tokens bound to the plan the user was shown, under a new credential revision. It is a
// rotation: the running generation is retired first, so nothing keeps using what the server was lent before.
func (h *Host) storeSignIn(ctx context.Context, serverID, shownPlan string, session oauthSession) error {
	plan, err := h.planMatching(ctx, serverID, shownPlan)
	if err != nil {
		return ErrChangedDuringEntry
	}
	if !resourceServes(session.Resource, plan.Target.URL) {
		return fmt.Errorf("%w: the tokens were issued for another resource", ErrSignInRefused)
	}
	err = h.whileRotating(serverID, func() error {
		revision := randomSuffix()
		if err := writeOAuthSession(h.deps.Keychain, serverID, revision, session); err != nil {
			return err
		}
		bind(h.deps.Ledger, plan, oauthSink, oauthSessionReference, revision)
		return nil
	})
	if err != nil {
		return err
	}
	h.forgetSignInState(serverID)
	h.ResetFailures(serverID)
	return nil
}
