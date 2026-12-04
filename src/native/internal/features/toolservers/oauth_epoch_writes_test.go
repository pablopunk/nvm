package toolservers

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/fixtures/oauthmcp"
)

// TestAStaleReaderNeverMovesTheEpoch: a reader holding the entry as it was before the user saved another one and signed
// in again (an overview computed earlier) cannot make that newer sign-in stale.
func TestAStaleReaderNeverMovesTheEpoch(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	staleConfig, err := h.file.Read()
	if err != nil {
		t.Fatal(err)
	}
	stale, _ := staleConfig.Server("remote")
	stalePlan := h.plan("remote")
	if err := h.host.ReplaceEntry(context.Background(), "remote", `{"type": "http", "url": "`+h.fake.MCPURL+`", "timeout": 7}`); err != nil {
		t.Fatal(err)
	}
	h.mustSignIn()
	epoch := h.ledger.CredentialEpoch("remote").Epoch
	h.host.signInOverview(stale, stalePlan)
	h.host.syncCredentialEpochs()
	if h.ledger.CredentialEpoch("remote").Epoch != epoch {
		t.Fatal("a stale reader moved the epoch")
	}
	if row := h.overview(); row.SignIn != SignInSignedIn {
		t.Fatalf("row = %+v; want the newer sign-in kept", row)
	}
}

// TestDisablingAServerEndsItsSignIn: the disabled flag is part of what the epoch watches.
func TestDisablingAServerEndsItsSignIn(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.mustSignIn()
	ctx := context.Background()
	if err := h.host.SetEnabled(ctx, "remote", false); err != nil {
		t.Fatal(err)
	}
	if err := h.host.SetEnabled(ctx, "remote", true); err != nil {
		t.Fatal(err)
	}
	if row := h.overview(); row.Status != StatusNeedsSignIn {
		t.Fatalf("row = %+v; want needs sign-in after a disable", row)
	}
}

// TestALate401ForAnEarlierBearerChangesNothing: handler A carried the first token and is late; meanwhile B was installed
// by a forced refresh and refused. A's 401 then arrives and must leave every refusal state as B left it.
func TestALate401ForAnEarlierBearerChangesNothing(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.mustSignIn()
	started, err := h.host.Start(context.Background(), "remote")
	if err != nil {
		t.Fatal(err)
	}
	a, _, _ := h.storedSession()
	h.host.recordUnauthorized(started.generation, signInChallenge{}, a.authorization())
	b, err := h.host.currentOAuthSession(context.Background(), "remote", h.lease(), false)
	if err != nil {
		t.Fatal(err)
	}
	h.host.recordUnauthorized(started.generation, signInChallenge{}, "Bearer someone-else")
	before := h.refusalState()
	h.host.recordUnauthorized(started.generation, signInChallenge{}, a.authorization())
	if after := h.refusalState(); after != before {
		t.Fatalf("a late 401 for the earlier bearer changed %+v into %+v", before, after)
	}
	if h.overview().Status == StatusNeedsSignIn || h.host.bearerRejected("remote", b.AccessToken) {
		t.Fatal("a late 401 for the earlier bearer refused the current one")
	}
}

type refusalSnapshot struct{ rejected, forced string }

func (h *oauthHarness) refusalState() refusalSnapshot {
	h.host.mu.Lock()
	defer h.host.mu.Unlock()
	state := h.host.signIns["remote"]
	return refusalSnapshot{state.rejectedBearer, state.forcedBearer}
}

// TestSignOutIsOfferedWheneverTokensAreStored: an unavailable row and a row whose entry now sets its own Authorization
// header both still say tokens are stored, so Sign Out can forget them.
func TestSignOutIsOfferedWheneverTokensAreStored(t *testing.T) {
	for name, config := range map[string]string{
		"unavailable": `{"mcpServers": {"remote": {"type": "sse", "url": "https://example.com/sse"}}}`,
		"own header":  `{"mcpServers": {"remote": {"type": "http", "url": "https://example.com/mcp", "headers": {"Authorization": "Bearer ${secret:key}"}}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			h := newOAuthHarness(t, oauthmcp.Options{})
			h.mustSignIn()
			h.files.Seed(testConfigPath, []byte(config))
			if row := h.overview(); !row.StoredSignIn {
				t.Fatalf("row = %+v; want the stored tokens reported", row)
			}
			if err := h.host.SignOut(context.Background(), "remote"); err != nil {
				t.Fatal(err)
			}
			if row := h.overview(); row.StoredSignIn {
				t.Fatal("sign-out kept the tokens")
			}
		})
	}
}

// TestRetirementCancelsARefreshOfTheRunningServer: a refresh made for a request of the running generation is cancelled
// when sign-out retires that generation; the sign-out then forgets the stored pair and revokes it.
func TestRetirementCancelsARefreshOfTheRunningServer(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{ExpiresIn: 120})
	h.mustSignIn()
	old, _, _ := h.storedSession()
	started, err := h.host.Start(context.Background(), "remote")
	if err != nil {
		t.Fatal(err)
	}
	h.advance(2 * time.Minute)
	held, release := holdTokens(h.fake, "refresh_token")
	defer release()
	lent := make(chan error, 1)
	go func() {
		_, err := h.host.oauthAuthorization(started.generation, false)
		lent <- err
	}()
	<-held
	if err := h.host.SignOut(context.Background(), "remote"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-lent:
		if err == nil {
			t.Fatal("the cancelled refresh lent a token")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("retirement did not cancel the refresh")
	}
	if !h.retired(started.generation) {
		t.Fatal("sign-out left the generation running")
	}
	if _, _, err := h.storedSession(); err == nil {
		t.Fatal("sign-out kept the tokens")
	}
	if !slices.Contains(h.fake.RevokedTokens(), old.RefreshToken) {
		t.Fatalf("revoked = %v; want the stored pair revoked", h.fake.RevokedTokens())
	}
}
