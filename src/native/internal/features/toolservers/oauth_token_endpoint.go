package toolservers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// tokenAnswer is a token endpoint's JSON answer (RFC 6749 section 5).
type tokenAnswer struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Error        string `json:"error"`
}

// tokenGrantRefused is a token endpoint's terminal refusal of a grant, such as an expired or revoked refresh token.
// Only its error code is kept: the description is server text.
type tokenGrantRefused struct{ code string }

func (e tokenGrantRefused) Error() string {
	return fmt.Sprintf("%v: %s", ErrSignInRefused, e.code)
}

func (e tokenGrantRefused) Unwrap() error { return ErrSignInRefused }

// requestTokens posts one token request (an authorization code exchange or a refresh) with the RFC 8707 resource
// indicator, and returns the session it yields, issued at now. Values the answer leaves out (a refresh token a refresh
// did not rotate) are kept from session. Only bearer tokens are accepted. A service that is busy (429), failing (5xx)
// or unreachable is a transient ErrSignInServiceUnavailable; any other refusal is terminal (tokenGrantRefused).
func requestTokens(ctx context.Context, endpoints signInEndpoints, session oauthSession, form url.Values, now time.Time) (oauthSession, error) {
	form.Set("resource", session.Resource)
	basic := clientCredentials(session, form)
	answered, err := endpoints.post(ctx, session.TokenEndpoint, form, basic)
	if err != nil || answered.Status == 429 || answered.Status >= 500 {
		return oauthSession{}, ErrSignInServiceUnavailable
	}
	var answer tokenAnswer
	if err := json.Unmarshal(answered.Body, &answer); err != nil && answered.Status/100 == 2 {
		return oauthSession{}, fmt.Errorf("%w: the answer is not JSON", ErrSignInRefused)
	}
	if answer.Error != "" || answered.Status/100 != 2 {
		return oauthSession{}, tokenGrantRefused{code: tokenErrorCode(answer.Error, answered.Status)}
	}
	if answer.AccessToken == "" || !strings.EqualFold(answer.TokenType, "bearer") {
		return oauthSession{}, fmt.Errorf("%w: the answer holds no bearer token", ErrSignInRefused)
	}
	session.AccessToken = answer.AccessToken
	if answer.RefreshToken != "" {
		session.RefreshToken = answer.RefreshToken
	}
	session.IssuedAt, session.Expiry = now, time.Time{}
	if answer.ExpiresIn > 0 {
		session.Expiry = now.Add(time.Duration(answer.ExpiresIn) * time.Second)
	}
	return session, nil
}

// clientCredentials adds the client to form and returns the Basic credentials to send instead, for a client the service
// registered with client_secret_basic.
func clientCredentials(session oauthSession, form url.Values) *platform.BasicAuth {
	form.Set("client_id", session.ClientID)
	if session.ClientSecret == "" {
		return nil
	}
	if session.ClientAuthBasic {
		return &platform.BasicAuth{User: session.ClientID, Password: session.ClientSecret}
	}
	form.Set("client_secret", session.ClientSecret)
	return nil
}

// tokenErrorCode is an RFC 6749 error code when it is one, else the HTTP status: never free server text.
func tokenErrorCode(code string, status int) string {
	switch code {
	case "invalid_request", "invalid_client", "invalid_grant", "unauthorized_client", "unsupported_grant_type", "invalid_scope", "invalid_target":
		return code
	}
	return fmt.Sprintf("HTTP %d", status)
}

// exchangeCode trades an authorization code and its PKCE verifier for tokens.
func exchangeCode(ctx context.Context, endpoints signInEndpoints, session oauthSession, code, verifier, redirectURI string, now time.Time) (oauthSession, error) {
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier}, "redirect_uri": {redirectURI}}
	return requestTokens(ctx, endpoints, session, form, now)
}

// refreshTokens trades the session's refresh token for a new access token.
func refreshTokens(ctx context.Context, endpoints signInEndpoints, session oauthSession, now time.Time) (oauthSession, error) {
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {session.RefreshToken}}
	return requestTokens(ctx, endpoints, session, form, now)
}

// revokeTokens asks the sign-in service to revoke the session's tokens (RFC 7009), refresh token first. It is best
// effort: sign-out forgets the tokens whatever the service answers.
func revokeTokens(ctx context.Context, endpoints signInEndpoints, session oauthSession) {
	if session.RevocationEndpoint == "" {
		return
	}
	for _, token := range []struct{ value, hint string }{{session.RefreshToken, "refresh_token"}, {session.AccessToken, "access_token"}} {
		if token.value == "" {
			continue
		}
		form := url.Values{"token": {token.value}, "token_type_hint": {token.hint}}
		_, _ = endpoints.post(ctx, session.RevocationEndpoint, form, clientCredentials(session, form))
	}
}
