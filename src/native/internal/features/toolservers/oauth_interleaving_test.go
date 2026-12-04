package toolservers

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/fixtures/oauthmcp"
)

// TestACommitNeedsThePlanItsAttemptValidated: an attempt validated plan A; a save then put a tenant header on the same
// URL and approved plan B. Even with the epoch the attempt holds matching the current one, the commit is refused
// because the approved plan is not the one the attempt validated.
func TestACommitNeedsThePlanItsAttemptValidated(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	_, attempt, done, err := h.host.beginSignIn(context.Background(), "remote", h.token("remote"))
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	h.files.Seed(testConfigPath, []byte(strings.Replace(remoteConfig(h.fake.MCPURL), `"type": "http",`, `"type": "http", "headers": {"X-Tenant": "b"},`, 1)))
	h.approve("remote")
	h.host.syncCredentialEpochs()
	attempt.epoch = h.ledger.CredentialEpoch("remote").Epoch
	session := oauthSession{Resource: h.fake.MCPURL, AccessToken: "a", Epoch: attempt.epoch}
	if err := h.host.storeSignIn(context.Background(), "remote", attempt, session); !errors.Is(err, ErrChangedDuringEntry) {
		t.Fatalf("commit = %v; want it refused for another plan", err)
	}
	if _, _, err := h.storedSession(); err == nil {
		t.Fatal("tokens were stored for a plan the attempt never validated")
	}
}

// TestAReaderThatReadBeforeAWriteCannotMoveTheEpoch: hand-edit detection reads mcp.json inside the credential lock, so
// a pass that started before a locked write of a new entry, and takes the lock only after it, sees the new entry and
// leaves the epoch where the write put it.
func TestAReaderThatReadBeforeAWriteCannotMoveTheEpoch(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.host.credentialMu.Lock()
	passed := make(chan struct{})
	go func() {
		h.host.RecordHandEdits(context.Background())
		close(passed)
	}()
	time.Sleep(50 * time.Millisecond)
	if err := h.file.Update(func(editor *ConfigEditor) error {
		return editor.SetField("remote", "timeout", 9)
	}); err != nil {
		h.host.credentialMu.Unlock()
		t.Fatal(err)
	}
	h.host.syncCredentialEpochsLocked()
	written := h.ledger.CredentialEpoch("remote").Epoch
	h.host.credentialMu.Unlock()
	<-passed
	if got := h.ledger.CredentialEpoch("remote").Epoch; got != written {
		t.Fatalf("epoch = %d after the late reader; the write left it at %d", got, written)
	}
}

// TestALate401WaitingBeforeItsCheckChangesNothing: A's 401 has arrived and waits just before its check; meanwhile a
// forced refresh installs B and B is refused. When A resumes, neither the refusal state nor the generation's count of
// refusals moves.
func TestALate401WaitingBeforeItsCheckChangesNothing(t *testing.T) {
	h := newOAuthHarness(t, oauthmcp.Options{})
	h.mustSignIn()
	started, err := h.host.Start(context.Background(), "remote")
	if err != nil {
		t.Fatal(err)
	}
	a, _, _ := h.storedSession()
	h.host.recordUnauthorized(started.generation, signInChallenge{}, a.authorization())
	waiting, resume := make(chan struct{}), make(chan struct{})
	h.host.beforeRefusalCheck = func() {
		close(waiting)
		<-resume
	}
	late := make(chan struct{})
	go func() {
		h.host.recordUnauthorized(started.generation, signInChallenge{}, a.authorization())
		close(late)
	}()
	<-waiting
	h.host.beforeRefusalCheck = nil
	b, err := h.host.currentOAuthSession(context.Background(), "remote", h.lease(), false)
	if err != nil {
		t.Fatal(err)
	}
	h.host.recordUnauthorized(started.generation, signInChallenge{}, b.authorization())
	before, count := h.refusalState(), h.host.unauthorizedCount(started.generation)
	close(resume)
	<-late
	if after := h.refusalState(); after != before {
		t.Fatalf("the late 401 changed %+v into %+v", before, after)
	}
	if after := h.host.unauthorizedCount(started.generation); after != count {
		t.Fatalf("the late 401 moved the refusal count from %d to %d", count, after)
	}
}
