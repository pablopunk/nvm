package toolservers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"slices"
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
	ctx, attempt, done, err := h.beginSignIn(ctx, serverID, shownPlan)
	if err != nil {
		return err
	}
	defer done()
	session, err := h.authorize(ctx, attempt.plan)
	if err != nil {
		return err
	}
	session.Epoch = attempt.epoch
	return h.storeSignIn(ctx, serverID, attempt, session)
}

// signInPlan is the server and its shown plan, of an approved HTTP server that does not set its own Authorization
// header. beginSignIn reads it under the credential lock, with the epoch.
func (h *Host) signInPlan(ctx context.Context, serverID, shownPlan string) (ServerConfig, LaunchPlan, error) {
	server, plan, err := h.serverAndPlan(ctx, serverID)
	if err != nil {
		return ServerConfig{}, LaunchPlan{}, err
	}
	if PlanToken(plan, server.Timeout) != shownPlan {
		return ServerConfig{}, LaunchPlan{}, ErrPlanChanged
	}
	if !planTakesOAuth(plan) {
		return ServerConfig{}, LaunchPlan{}, fmt.Errorf("%w: only remote servers without their own Authorization header sign in", ErrSignInUnsupported)
	}
	if err := checkLaunchApproval(h.deps.Ledger, plan); err != nil {
		return ServerConfig{}, LaunchPlan{}, err
	}
	return server, plan, nil
}

// authorize runs the browser part of a sign-in and returns the tokens it got. Every endpoint, the authorization page
// included, passed the plan's sign-in policy before the browser opens, and the answer must come from the issuer the
// metadata named before any token request is sent.
func (h *Host) authorize(ctx context.Context, plan LaunchPlan) (oauthSession, error) {
	service, err := h.discoverSignIn(ctx, plan, h.challengeFor(plan))
	if err != nil {
		return oauthSession{}, err
	}
	state, verifier := randomURLToken(), randomURLToken()
	receiver, err := platform.ListenLoopbackRedirect(loopbackCallbackPath, belongsToSignIn(state))
	if err != nil {
		return oauthSession{}, err
	}
	defer receiver.Close()
	session, err := h.signInClient(ctx, plan, service, receiver.URI())
	if err != nil {
		return oauthSession{}, err
	}
	if err := h.deps.Browser.OpenSignInPage(ctx, authorizationURL(service, session.ClientID, receiver.URI(), state, verifier)); err != nil {
		return oauthSession{}, errors.New("cannot open the browser for the sign-in")
	}
	answer, err := waitForSignInAnswer(ctx, receiver)
	if err != nil {
		return oauthSession{}, err
	}
	if err := checkSignInAnswer(answer, service.Meta); err != nil {
		return oauthSession{}, err
	}
	exchanged, err := exchangeCode(ctx, h.signInEndpointsFor(service.Policy), session, answer.Get("code"), verifier, receiver.URI(), h.deps.Clock.Now())
	if ctx.Err() != nil {
		return oauthSession{}, ErrSignInCancelled
	}
	return exchanged, err
}

// signInClient is the session a sign-in starts from: the endpoints, the resource, the network policy and the client
// Nevermind signs in as, which is the client ID the user set or one the service registers now for exactly this redirect
// URI with an authentication method the host supports.
func (h *Host) signInClient(ctx context.Context, plan LaunchPlan, service signInService, redirectURI string) (oauthSession, error) {
	session := oauthSession{
		Resource: service.Resource, Issuer: service.Meta.Issuer, TokenEndpoint: service.Meta.TokenEndpoint,
		RevocationEndpoint: service.Meta.RevocationEndpoint, Policy: service.Policy,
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
	}, platform.ToolServerSignInClient(h.deps.HTTP, service.Policy))
	if err != nil {
		return oauthSession{}, registrationRefusal(err)
	}
	if err := checkRegistration(registered, redirectURI); err != nil {
		return oauthSession{}, err
	}
	session.ClientID, session.ClientSecret = registered.ClientID, registered.ClientSecret
	session.ClientAuthBasic = clientAuthMethod(registered) == "client_secret_basic"
	return session, nil
}

// checkRegistration refuses a registration that did not keep exactly the loopback redirect URI sent, or that asks for a
// client authentication method the host does not support.
func checkRegistration(registered *oauthex.ClientRegistrationResponse, redirectURI string) error {
	if !slices.Contains(registered.RedirectURIs, redirectURI) {
		return fmt.Errorf("%w: the service registered another redirect address", ErrSignInRefused)
	}
	switch clientAuthMethod(registered) {
	case "none":
		return nil
	case "client_secret_post", "client_secret_basic":
		if registered.ClientSecret != "" {
			return nil
		}
		return fmt.Errorf("%w: the service named a client secret method but issued no secret", ErrSignInRefused)
	}
	return fmt.Errorf("%w: the service asks for a client authentication Nevermind does not support", ErrSignInRefused)
}

// clientAuthMethod is the registered token endpoint authentication method. When the answer leaves it out, RFC 7591
// makes it client_secret_basic for a client with a secret; a client without one is public.
func clientAuthMethod(registered *oauthex.ClientRegistrationResponse) string {
	switch {
	case registered.TokenEndpointAuthMethod != "":
		return registered.TokenEndpointAuthMethod
	case registered.ClientSecret != "":
		return "client_secret_basic"
	}
	return "none"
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

// checkSignInAnswer refuses an answer that names no code or another issuer (RFC 9207), before any token request: iss
// must be the metadata's issuer exactly. A service that sends no iss, and does not say it would, is accepted only when
// its issuer has no path and its authorization page and token endpoint, from that exactly matched metadata, are on the
// issuer's own origin, so an answer from another authorization server cannot be traded at this one's token endpoint.
func checkSignInAnswer(answer url.Values, meta *oauthex.AuthServerMeta) error {
	if code := answer.Get("error"); code != "" {
		return tokenGrantRefused{code: tokenErrorCode(code, 400)}
	}
	if answer.Get("code") == "" {
		return fmt.Errorf("%w: no authorization code came back", ErrSignInRefused)
	}
	issuer, sent := answer.Get("iss"), answer.Has("iss")
	switch {
	case sent && issuer != meta.Issuer:
		return fmt.Errorf("%w: the answer came from another issuer", ErrSignInStateCheck)
	case !sent && meta.AuthorizationResponseIssParameterSupported:
		return fmt.Errorf("%w: the answer did not name its issuer", ErrSignInStateCheck)
	case !sent && (issuerHasPath(meta.Issuer) || !sameOrigin(meta.AuthorizationEndpoint, meta.Issuer) || !sameOrigin(meta.TokenEndpoint, meta.Issuer)):
		return fmt.Errorf("%w: the answer did not name its issuer and the service's endpoints are elsewhere", ErrSignInStateCheck)
	}
	return nil
}

// issuerHasPath reports whether an issuer names a path, as a tenant of a shared authorization server does.
func issuerHasPath(issuer string) bool {
	parsed, err := url.Parse(issuer)
	return err != nil || parsed.Path != ""
}

func sameOrigin(a, b string) bool {
	left, err := url.Parse(a)
	if err != nil {
		return false
	}
	right, err := url.Parse(b)
	return err == nil && left.Scheme == right.Scheme && strings.EqualFold(left.Host, right.Host)
}

// storeSignIn commits a sign-in: under the credential lock, with refreshes excluded, it stores the tokens only while
// the attempt is the server's current one, was not cancelled and its context has not ended, the server's credential
// epoch is still the one the attempt began in (no edit, re-approval or sign-out since), and the plan configured and
// approved now is the very plan the attempt validated. The tokens are bound to that plan in that epoch under a new
// credential revision. It is a rotation: the running generation is retired first.
func (h *Host) storeSignIn(ctx context.Context, serverID string, attempt *signInAttempt, session oauthSession) error {
	err := h.whileRotating(serverID, true, func() error {
		h.syncCredentialEpochsLocked()
		_, plan, err := h.serverAndPlan(ctx, serverID)
		approval, approved := h.deps.Ledger.LaunchApproval(serverID)
		if err != nil || checkLaunchApproval(h.deps.Ledger, plan) != nil || !approved ||
			plan.Fingerprint() != attempt.fingerprint || approval.Fingerprint != attempt.fingerprint ||
			h.credentialEpochOf(serverID) != attempt.epoch {
			return ErrChangedDuringEntry
		}
		if !resourceServes(session.Resource, plan.Target.URL) {
			return fmt.Errorf("%w: the tokens were issued for another resource", ErrSignInRefused)
		}
		if !h.attemptMayCommit(serverID, attempt) {
			return ErrSignInSuperseded
		}
		revision := randomSuffix()
		if err := writeOAuthSession(h.deps.Keychain, serverID, revision, session); err != nil {
			return err
		}
		bindOAuth(h.deps.Ledger, plan, revision, attempt.epoch)
		h.rememberLent(serverID, session)
		return nil
	})
	if err != nil {
		return err
	}
	h.forgetSignInState(serverID)
	h.ResetFailures(serverID)
	return nil
}
