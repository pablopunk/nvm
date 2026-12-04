package toolservers

import (
	"crypto/sha256"
	"encoding/hex"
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
	ErrSignInSuperseded  = errors.New("a newer sign-in or a sign-out replaced this sign-in; nothing was stored")
	// ErrSignInServiceUnavailable is a transient failure of the sign-in service (busy, down or unreachable): the stored
	// sign-in is kept and refreshed later.
	ErrSignInServiceUnavailable = errors.New("the server's sign-in service is not answering; try again in a moment")
)

var (
	oauthSessionReference = Reference{Kind: ReferenceOAuth, Name: "session"}
	oauthClientReference  = Reference{Kind: ReferenceOAuth, Name: "client"}
	// oauthSink is where a signed-in server's access token goes: the Authorization header of its exact target.
	oauthSink = Sink{Kind: SinkHeader, Name: "Authorization"}
)

// maxTokenRefreshMargin is how long before its expiry an access token is refreshed at most; a short-lived token is
// refreshed a quarter of its lifetime early instead, so it is not refreshed on every request.
const maxTokenRefreshMargin = time.Minute

// oauthSession is what one sign-in stored in the keychain: the tokens, the resource they were issued for, where they
// are refreshed and revoked, and the network policy those requests follow, so a sign-out can revoke without the current
// config. It is a lent credential: it never leaves the host, and server output is scrubbed of it.
type oauthSession struct {
	Resource           string                `json:"resource"`
	Issuer             string                `json:"issuer"`
	TokenEndpoint      string                `json:"tokenEndpoint"`
	RevocationEndpoint string                `json:"revocationEndpoint,omitempty"`
	Policy             platform.SignInPolicy `json:"policy"`
	ClientID           string                `json:"clientId"`
	ClientSecret       string                `json:"clientSecret,omitempty"`
	ClientAuthBasic    bool                  `json:"clientAuthBasic,omitempty"`
	AccessToken        string                `json:"accessToken"`
	RefreshToken       string                `json:"refreshToken,omitempty"`
	IssuedAt           time.Time             `json:"issuedAt,omitzero"`
	Expiry             time.Time             `json:"expiry,omitzero"`
	// Epoch is the credential epoch the sign-in was made in; a stored session of another epoch is never lent.
	Epoch uint64 `json:"epoch"`
}

// usableAt reports whether the access token has not expired at now. A token without an expiry is used until the
// server refuses it.
func (s oauthSession) usableAt(now time.Time) bool {
	return s.AccessToken != "" && (s.Expiry.IsZero() || now.Before(s.Expiry))
}

// dueForRefreshAt reports whether a token that can be refreshed should be, at now: within the smaller of a minute and
// a quarter of its lifetime of its expiry.
func (s oauthSession) dueForRefreshAt(now time.Time) bool {
	if s.RefreshToken == "" || s.Expiry.IsZero() {
		return false
	}
	margin := maxTokenRefreshMargin
	if lifetime := s.Expiry.Sub(s.IssuedAt); !s.IssuedAt.IsZero() && lifetime/4 < margin {
		margin = lifetime / 4
	}
	return !now.Add(margin).Before(s.Expiry)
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

// syncCredentialEpochs is the one path that notices edits of mcp.json: under the credential lock it reads the file
// afresh and advances the credential epoch of every server whose entry (its disabled flag and timeout included)
// differs from the one its epoch last saw. Because the read happens inside the lock, a reader holding an older copy of
// the file can never move an epoch, forward or back; epochs only ever advance.
func (h *Host) syncCredentialEpochs() {
	h.credentialMu.Lock()
	defer h.credentialMu.Unlock()
	h.syncCredentialEpochsLocked()
}

// syncCredentialEpochsLocked is syncCredentialEpochs for a caller that holds the credential lock.
func (h *Host) syncCredentialEpochsLocked() {
	config, err := h.deps.File.Read()
	if err != nil {
		return
	}
	for _, server := range config.Servers {
		h.deps.Ledger.AdvanceCredentialEpoch(server.ID, epochEntryHash(server))
	}
}

// credentialEpochOf is the server's credential epoch as recorded; reading it never advances it.
func (h *Host) credentialEpochOf(serverID string) uint64 {
	return h.deps.Ledger.CredentialEpoch(serverID).Epoch
}

// updateConfig writes mcp.json and advances the epochs of the entries it changed in the same step, under the
// credential lock.
func (h *Host) updateConfig(change func(*ConfigEditor) error) error {
	h.credentialMu.Lock()
	defer h.credentialMu.Unlock()
	if err := h.deps.File.Update(change); err != nil {
		return err
	}
	h.syncCredentialEpochsLocked()
	return nil
}

// approveLaunch is the explicit approval of plan, with the server's credential epoch advanced in the same step under
// the credential lock, so a sign-in made before a re-approval never counts after it.
func (h *Host) approveLaunch(plan LaunchPlan, source ApprovalSource) {
	h.credentialMu.Lock()
	defer h.credentialMu.Unlock()
	ApproveLaunch(h.deps.Ledger, plan, source)
	h.deps.Ledger.AdvanceCredentialEpoch(plan.ServerID, "")
}

// oauthBinding is the binding that lends a server's sign-in to plan in epoch, if the server is signed in for exactly
// that.
func oauthBinding(bindings []CredentialBinding, plan LaunchPlan, epoch uint64) (CredentialBinding, bool) {
	binding, ok := findBinding(bindings, plan.ServerID, plan.Fingerprint(), oauthSink, oauthSessionReference)
	return binding, ok && binding.Epoch == epoch
}

// hasStaleOAuthBinding reports whether the server was signed in under another plan or epoch: an edit, re-approval or
// sign-out since then needs a new sign-in.
func hasStaleOAuthBinding(bindings []CredentialBinding, plan LaunchPlan, epoch uint64) bool {
	for _, binding := range bindings {
		if binding.Reference == oauthSessionReference && (binding.Fingerprint != plan.Fingerprint() || binding.Epoch != epoch) {
			return true
		}
	}
	return false
}

// bindOAuth binds a new sign-in of revision to plan in epoch, replacing every earlier sign-in binding of the server.
func bindOAuth(ledger Ledger, plan LaunchPlan, revision string, epoch uint64) {
	kept := []CredentialBinding{{
		ServerID: plan.ServerID, Fingerprint: plan.Fingerprint(), Sink: oauthSink, Reference: oauthSessionReference,
		Revision: revision, Epoch: epoch,
	}}
	for _, existing := range ledger.CredentialBindings(plan.ServerID) {
		if existing.Reference != oauthSessionReference {
			kept = append(kept, existing)
		}
	}
	ledger.SetCredentialBindings(plan.ServerID, kept)
}

// bearerKey names one access token in the host's refresh memory without keeping its value.
func bearerKey(authorization string) string {
	sum := sha256.Sum256([]byte(strings.TrimPrefix(authorization, "Bearer ")))
	return hex.EncodeToString(sum[:])
}

// readOAuthClientID is the client ID the user set for a server whose sign-in service does not register apps.
func readOAuthClientID(keychain platform.Keychain, serverID string) (string, bool) {
	item, err := readCredentialItem(keychain, keychainAccount(serverID, oauthClientReference))
	if err != nil || strings.TrimSpace(item.Value) == "" {
		return "", false
	}
	return strings.TrimSpace(item.Value), true
}
