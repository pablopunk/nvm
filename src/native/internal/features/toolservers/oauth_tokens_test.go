package toolservers

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/fixtures/oauthmcp"
	"github.com/pablopunk/nvm/native/internal/platform"
)

func addressClass(name string) platform.AddressClass {
	return platform.AddressClass(name)
}

// retired reports whether gen was retired, read under the host lock.
func (h *oauthHarness) retired(gen *generation) bool {
	h.host.mu.Lock()
	defer h.host.mu.Unlock()
	return gen.state == generationRetired
}

// TestAnExpiredTokenIsRefreshedUnderTheSameRevision: a token about to expire is refreshed before the request leaves; the
// sign-in keeps its revision, so the running generation and the grants bound to it stay.
func TestAnExpiredTokenIsRefreshedUnderTheSameRevision(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{ExpiresIn: 120})
	h.mustSignIn()
	started, err := h.host.Start(context.Background(), "remote")
	if err != nil {
		t.Fatal(err)
	}
	before, revision, _ := h.storedSession()
	h.advance(2 * time.Minute)
	h.fake.ExpireAccessTokens()
	if result, err := h.call("whoami"); err != nil || !strings.Contains(string(result.Content), "fixture user") {
		t.Fatalf("call after expiry = %s, %v", result.Content, err)
	}
	after, afterRevision, _ := h.storedSession()
	if h.fake.Refreshes() != 1 || after.AccessToken == before.AccessToken || afterRevision != revision {
		t.Fatalf("refreshes = %d, token changed %v, revision %q -> %q", h.fake.Refreshes(), after.AccessToken != before.AccessToken, revision, afterRevision)
	}
	again, err := h.host.Start(context.Background(), "remote")
	if err != nil || again.BindingsFingerprint != started.BindingsFingerprint || again.generation != started.generation {
		t.Fatalf("the refresh replaced the generation or its bindings: %v", err)
	}
	if h.fake.LastAuthorization() != "Bearer "+after.AccessToken {
		t.Fatalf("server saw %q", h.fake.LastAuthorization())
	}
}

// TestConcurrentRefreshesOfOneServerAreSerialized: many requests that find the token expired refresh it once; the
// service rotates refresh tokens, so a second refresh with the old one would be refused.
func TestConcurrentRefreshesOfOneServerAreSerialized(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{ExpiresIn: 120})
	h.mustSignIn()
	_, revision, _ := h.storedSession()
	h.advance(2 * time.Minute)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Go(func() {
			_, err := h.host.currentOAuthSession(context.Background(), "remote", revision, h.fake.MCPURL, false)
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("refresh = %v", err)
		}
	}
	if h.fake.Refreshes() != 1 {
		t.Fatalf("refreshes = %d; want 1", h.fake.Refreshes())
	}
}

// TestARevokedSignInNeedsANewSignIn: when the service revoked the app, the server's 401 gets one refresh attempt, whose
// refusal makes the server need a new sign-in.
func TestARevokedSignInNeedsANewSignIn(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.mustSignIn()
	if _, err := h.call("whoami"); err != nil {
		t.Fatal(err)
	}
	h.fake.RevokeAll()
	if _, err := h.call("whoami"); !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("call after revocation = %v; want ErrNeedsSignIn", err)
	}
	if _, err := h.call("whoami"); !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("next call = %v; want ErrNeedsSignIn", err)
	}
	if row := h.overview(); row.Status != StatusNeedsSignIn {
		t.Fatalf("row = %+v; want needs sign-in", row)
	}
	h.mustSignIn()
	if _, err := h.call("whoami"); err != nil {
		t.Fatalf("call after a new sign-in = %v", err)
	}
}

// TestSignOutForgetsAndRevokesTheTokens: sign-out deletes the tokens and their binding, retires the server, asks the
// service to revoke both tokens, and leaves the server needing a sign-in.
func TestSignOutForgetsAndRevokesTheTokens(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.mustSignIn()
	session, _, _ := h.storedSession()
	started, err := h.host.Start(context.Background(), "remote")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.host.SignOut(context.Background(), "remote"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.storedSession(); err == nil || len(h.oauthBindings()) != 0 {
		t.Fatal("sign-out kept the tokens or their binding")
	}
	if !h.retired(started.generation) {
		t.Fatal("sign-out left the generation running")
	}
	revoked := h.fake.RevokedTokens()
	if !slices.Contains(revoked, session.RefreshToken) || !slices.Contains(revoked, session.AccessToken) {
		t.Fatalf("revoked = %v", revoked)
	}
	if _, err := h.host.Start(context.Background(), "remote"); !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("start after sign-out = %v", err)
	}
}

// TestTokensNeverReachToolOutput: a server that echoes the header it got shows the user and the model a redacted
// token, before and after a refresh.
func TestTokensNeverReachToolOutput(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{ExpiresIn: 120})
	h.mustSignIn()
	for round := range 2 {
		result, err := h.call("leak")
		session, _, _ := h.storedSession()
		if err != nil || containsAny(string(result.Content), session.secrets()...) || !strings.Contains(string(result.Content), redactedMark) {
			t.Fatalf("round %d: content = %s, %v", round, result.Content, err)
		}
		h.advance(2 * time.Minute)
	}
}

// TestANewSignInIsARotation: signing in again retires the running generation and changes the bindings its grants were
// bound to.
func TestANewSignInIsARotation(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.mustSignIn()
	first, err := h.host.Start(context.Background(), "remote")
	if err != nil {
		t.Fatal(err)
	}
	h.mustSignIn()
	second, err := h.host.Start(context.Background(), "remote")
	if err != nil {
		t.Fatal(err)
	}
	if !h.retired(first.generation) || second.BindingsFingerprint == first.BindingsFingerprint {
		t.Fatal("a new sign-in kept the old generation or bindings")
	}
}

// TestATokenIsNeverLentToAnotherTarget: after the server's URL changes, even on the same origin, the stored token is not
// lent: the server needs a new sign-in, and a token stored for another resource is refused outright.
func TestATokenIsNeverLentToAnotherTarget(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.mustSignIn()
	h.files.Seed(testConfigPath, []byte(remoteConfig(h.fake.MCPURL+"?tenant=b")))
	h.approve("remote")
	seen := h.fake.Requests()
	if _, err := h.host.Start(context.Background(), "remote"); !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("start of the edited server = %v; want ErrNeedsSignIn", err)
	}
	if row := h.overview(); row.Status != StatusNeedsSignIn {
		t.Fatalf("row = %+v", row)
	}
	if h.fake.Requests() != seen {
		t.Fatal("a request went out with the old token")
	}
	_, revision, _ := h.storedSession()
	if _, err := h.host.currentOAuthSession(context.Background(), "remote", revision, "https://other.example/mcp", false); !errors.Is(err, ErrNeedsSignIn) {
		t.Fatalf("lending to another resource = %v", err)
	}
}

// TestRemoveDeletesTheSignIn: removing a server deletes its tokens and the client ID set for it.
func TestRemoveDeletesTheSignIn(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.mustSignIn()
	if err := h.host.StoreOAuthClientID(context.Background(), "remote", h.token("remote"), []byte("typed")); err != nil {
		t.Fatal(err)
	}
	if err := h.host.Remove(context.Background(), "remote"); err != nil {
		t.Fatal(err)
	}
	for _, reference := range []Reference{oauthSessionReference, oauthClientReference} {
		if _, err := h.keychain.Get(KeychainService, keychainAccount("remote", reference)); err == nil {
			t.Errorf("%s survived the removal", reference)
		}
	}
}
