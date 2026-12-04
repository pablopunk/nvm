package toolservers

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// ReferenceOAuth is the host's own reference to what a sign-in stored for a server. No config can name it:
// parseReferences accepts only secret and env placeholders.
const ReferenceOAuth ReferenceKind = "oauth"

// OAuth sign-in errors. None carries server text.
var (
	ErrNeedsSignIn       = errors.New("the server needs you to sign in from MCP Servers")
	ErrSignInNeedsUser   = errors.New("signing in to an MCP server starts only from MCP Servers")
	ErrNeedsClientID     = errors.New("the server's sign-in service does not register apps; set an OAuth client ID in MCP Servers")
	ErrSignInUnsupported = errors.New("the server does not offer a sign-in Nevermind can use")
	ErrSignInStateCheck  = errors.New("the sign-in answer did not match the request; nothing was stored")
	ErrSignInCancelled   = errors.New("sign-in was cancelled or timed out")
	ErrSignInRefused     = errors.New("the sign-in service refused the request")
)

var (
	oauthSessionReference = Reference{Kind: ReferenceOAuth, Name: "session"}
	oauthClientReference  = Reference{Kind: ReferenceOAuth, Name: "client"}
	// oauthSink is where a signed-in server's access token goes: the Authorization header of its exact target.
	oauthSink = Sink{Kind: SinkHeader, Name: "Authorization"}
)

// tokenRefreshMargin is how long before its expiry an access token is refreshed, so a request never leaves with a token
// that expires on the way.
const tokenRefreshMargin = time.Minute

// oauthSession is what one sign-in stored in the keychain: the tokens, the resource they were issued for, and where they
// are refreshed and revoked. It is a lent credential: it never leaves the host, and server output is scrubbed of it.
type oauthSession struct {
	Resource           string    `json:"resource"`
	Issuer             string    `json:"issuer"`
	TokenEndpoint      string    `json:"tokenEndpoint"`
	RevocationEndpoint string    `json:"revocationEndpoint,omitempty"`
	ClientID           string    `json:"clientId"`
	ClientSecret       string    `json:"clientSecret,omitempty"`
	ClientAuthBasic    bool      `json:"clientAuthBasic,omitempty"`
	AccessToken        string    `json:"accessToken"`
	RefreshToken       string    `json:"refreshToken,omitempty"`
	Expiry             time.Time `json:"expiry,omitzero"`
}

// freshAt reports whether the access token can still be lent at now. A token without an expiry is used until the server
// refuses it.
func (s oauthSession) freshAt(now time.Time) bool {
	return s.AccessToken != "" && (s.Expiry.IsZero() || now.Add(tokenRefreshMargin).Before(s.Expiry))
}

// authorization is the header value the session lends.
func (s oauthSession) authorization() string {
	return "Bearer " + s.AccessToken
}

// secrets are every value of the session that server output is scrubbed of.
func (s oauthSession) secrets() []string {
	values := []string{s.AccessToken, s.RefreshToken, s.ClientSecret}
	kept := values[:0]
	for _, value := range values {
		if value != "" {
			kept = append(kept, value)
		}
	}
	return kept
}

// planTakesOAuth reports whether a plan can carry a sign-in: an HTTP server that does not set its own Authorization
// header, literal or placeholder.
func planTakesOAuth(plan LaunchPlan) bool {
	if plan.Transport != TransportHTTP || plan.Target == nil {
		return false
	}
	for name := range plan.Headers {
		if strings.EqualFold(name, oauthSink.Name) {
			return false
		}
	}
	for _, slot := range plan.Credentials {
		if strings.EqualFold(slot.Sink.Name, oauthSink.Name) {
			return false
		}
	}
	return true
}

// readOAuthSession reads one snapshot of a server's sign-in and the revision it was stored under.
func readOAuthSession(keychain platform.Keychain, serverID string) (oauthSession, string, error) {
	item, err := readCredentialItem(keychain, keychainAccount(serverID, oauthSessionReference))
	if err != nil {
		return oauthSession{}, "", fmt.Errorf("%w: %v", ErrNeedsSignIn, err)
	}
	var session oauthSession
	if err := json.Unmarshal([]byte(item.Value), &session); err != nil || session.AccessToken == "" {
		return oauthSession{}, "", fmt.Errorf("%w: the stored sign-in is unreadable", ErrNeedsSignIn)
	}
	return session, item.Revision, nil
}

// writeOAuthSession stores session under revision: a new revision for a sign-in, the same one for a refresh.
func writeOAuthSession(keychain platform.Keychain, serverID, revision string, session oauthSession) error {
	encoded, err := json.Marshal(session)
	if err != nil {
		return err
	}
	return writeCredentialItem(keychain, keychainAccount(serverID, oauthSessionReference), credentialItem{Revision: revision, Value: string(encoded)})
}

// oauthBinding is the binding that lends a server's sign-in to plan, if the server is signed in for exactly that plan.
func oauthBinding(bindings []CredentialBinding, plan LaunchPlan) (CredentialBinding, bool) {
	return findBinding(bindings, plan.ServerID, plan.Fingerprint(), oauthSink, oauthSessionReference)
}

// hasStaleOAuthBinding reports whether the server was signed in for another plan: an edit since then needs a new sign-in.
func hasStaleOAuthBinding(bindings []CredentialBinding, plan LaunchPlan) bool {
	for _, binding := range bindings {
		if binding.Reference == oauthSessionReference && binding.Fingerprint != plan.Fingerprint() {
			return true
		}
	}
	return false
}

// readOAuthClientID is the client ID the user set for a server whose sign-in service does not register apps.
func readOAuthClientID(keychain platform.Keychain, serverID string) (string, bool) {
	item, err := readCredentialItem(keychain, keychainAccount(serverID, oauthClientReference))
	if err != nil || strings.TrimSpace(item.Value) == "" {
		return "", false
	}
	return strings.TrimSpace(item.Value), true
}
