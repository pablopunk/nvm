package toolservers

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/fixtures/oauthmcp"
)

// holdTokens makes the fake hold the first token request of grantType until release closes, and reports when it is
// held. Later requests pass.
func holdTokens(server *oauthmcp.Server, grantType string) (held <-chan struct{}, release func()) {
	entered, gate := make(chan struct{}, 1), make(chan struct{})
	var seen atomic.Bool
	server.TokenGate = func(grant string) {
		if grant != grantType || seen.Swap(true) {
			return
		}
		entered <- struct{}{}
		<-gate
	}
	return entered, func() { close(gate) }
}

func signInAsync(h *oauthHarness) <-chan error {
	done := make(chan error, 1)
	token := h.token("remote")
	go func() { done <- h.host.SignIn(context.Background(), SignInFromMCPServers, "remote", token) }()
	return done
}

// TestSignOutDuringATokenExchangeStoresNothing: a sign-out while the attempt's code exchange is in flight cancels the
// attempt under the commit lock, so the tokens it gets are never stored.
func TestSignOutDuringATokenExchangeStoresNothing(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	held, release := holdTokens(h.fake, "authorization_code")
	done := signInAsync(h)
	<-held
	if err := h.host.SignOut(context.Background(), "remote"); err != nil {
		t.Fatal(err)
	}
	release()
	if err := <-done; err == nil {
		t.Fatal("a signed-out attempt reported success")
	}
	if _, _, err := h.storedSession(); err == nil || len(h.oauthBindings()) != 0 {
		t.Fatal("a signed-out attempt stored its tokens")
	}
}

// TestANewerSignInSupersedesOneInFlight: the attempt that began later is the only one that may commit.
func TestANewerSignInSupersedesOneInFlight(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	held, release := holdTokens(h.fake, "authorization_code")
	first := signInAsync(h)
	<-held
	if err := h.signIn(); err != nil {
		t.Fatalf("second SignIn = %v", err)
	}
	newest, revision, _ := h.storedSession()
	release()
	if err := <-first; err == nil {
		t.Fatal("the superseded attempt committed")
	}
	if stored, storedRevision, _ := h.storedSession(); stored.AccessToken != newest.AccessToken || storedRevision != revision {
		t.Fatal("the superseded attempt replaced the newer sign-in")
	}
}

// TestSignOutDuringARefreshOfARunningServerRevokesTheRotatedPair: while a call of the running server refreshes its
// token, a sign-out retires that generation through the real path, waits for the refresh, then deletes and revokes the
// newest pair, so no refresh token the service issued is left alive.
func TestSignOutDuringARefreshOfARunningServerRevokesTheRotatedPair(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{ExpiresIn: 120})
	h.mustSignIn()
	started, err := h.host.Start(context.Background(), "remote")
	if err != nil {
		t.Fatal(err)
	}
	h.advance(2 * time.Minute)
	held, release := holdTokens(h.fake, "refresh_token")
	called := make(chan error, 1)
	go func() {
		_, err := h.call("whoami")
		called <- err
	}()
	<-held
	signedOut := make(chan error, 1)
	go func() { signedOut <- h.host.SignOut(context.Background(), "remote") }()
	time.Sleep(50 * time.Millisecond)
	release()
	if err := <-signedOut; err != nil {
		t.Fatal(err)
	}
	<-called
	if !h.retired(started.generation) {
		t.Fatal("the running generation survived the sign-out")
	}
	if _, _, err := h.storedSession(); err == nil {
		t.Fatal("the refreshed session survived the sign-out")
	}
	deadline := time.Now().Add(5 * time.Second)
	for h.fake.LiveRefreshTokens() != 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if live := h.fake.LiveRefreshTokens(); live != 0 {
		t.Fatalf("%d refresh tokens are still alive after the sign-out", live)
	}
}

// TestSignOutNeedsNeitherTheCurrentConfigNorAWorkingRevocation: after the server's URL changed, sign-out still revokes
// with the endpoints and policy stored with the session; when the service refuses the revocation, the tokens are
// deleted anyway.
func TestSignOutNeedsNeitherTheCurrentConfigNorAWorkingRevocation(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.mustSignIn()
	session, _, _ := h.storedSession()
	h.files.Seed(testConfigPath, []byte(`{"mcpServers": {"remote": {"type": "http", "url": "https://elsewhere.example/mcp"}}}`))
	h.fake.RevokeStatus = 503
	if err := h.host.SignOut(context.Background(), "remote"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.storedSession(); err == nil || len(h.oauthBindings()) != 0 {
		t.Fatal("a failed revocation kept the tokens")
	}
	if !slices.Contains(h.fake.RevokedTokens(), session.RefreshToken) {
		t.Fatalf("revoked = %v; want the stored service asked", h.fake.RevokedTokens())
	}
}

// TestAnEditOrReApprovalNeedsANewSignIn: a timeout-only edit, and an edit to another plan and back, both leave the
// stored sign-in unlent.
func TestAnEditOrReApprovalNeedsANewSignIn(t *testing.T) {
	for name, edit := range map[string]func(h *oauthHarness){
		"timeout": func(h *oauthHarness) {
			h.files.Seed(testConfigPath, []byte(strings.Replace(remoteConfig(h.fake.MCPURL), `"type": "http",`, `"type": "http", "timeout": 5,`, 1)))
			h.host.RecordHandEdits(context.Background())
		},
		"there and back": func(h *oauthHarness) {
			h.files.Seed(testConfigPath, []byte(strings.Replace(remoteConfig(h.fake.MCPURL), `"type": "http",`, `"type": "http", "headers": {"X-Team": "b"},`, 1)))
			h.host.RecordHandEdits(context.Background())
			h.files.Seed(testConfigPath, []byte(remoteConfig(h.fake.MCPURL)))
			h.host.RecordHandEdits(context.Background())
		},
		"re-approval": func(h *oauthHarness) {
			h.approve("remote")
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newOAuthHarness(t, oauthmcp.Options{})
			h.mustSignIn()
			edit(h)
			if row := h.overview(); row.Status != StatusNeedsSignIn {
				t.Fatalf("row = %+v; want needs sign-in", row)
			}
			if _, err := h.host.Start(context.Background(), "remote"); !errors.Is(err, ErrNeedsSignIn) {
				t.Fatalf("start = %v", err)
			}
		})
	}
}
