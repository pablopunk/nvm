package toolservers

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform/real"
	"github.com/pablopunk/nvm/native/internal/store"
)

// TestFirstSightNeverBindsAStoredSecret: a hand-added entry that names ${secret:token} is accepted, but a value already
// in the keychain for that slot is not lent until the user binds it with "Use existing credential".
func TestFirstSightNeverBindsAStoredSecret(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	if _, err := publishCredentialItem(h.keychain, keychainAccount("echo", tokenReference), []byte("left-over")); err != nil {
		t.Fatal(err)
	}
	if status := h.overview("echo").Status; status != StatusNeedsBinding {
		t.Fatalf("status = %s; want the stored value waiting for an explicit binding", status)
	}
	if _, err := h.host.Start(context.Background(), "echo"); !errors.Is(err, ErrNeedsBinding) {
		t.Fatalf("start = %v; want the stored value not lent", err)
	}
}

// TestImportAbortsWhenItsPendingRecordIsNotDurable: when the pending record cannot be made durable, nothing is written
// to mcp.json and the earlier records, a tombstone's identity included, are back as they were.
func TestImportAbortsWhenItsPendingRecordIsNotDurable(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{"echo":{"command":"echo-mcp"}}}`)
	ctx := context.Background()
	h.overview("echo")
	if err := h.host.Remove(ctx, "echo"); err != nil {
		t.Fatal(err)
	}
	tomb, _ := h.ledger.LaunchApproval("echo")
	token, _, err := h.host.PreviewImportData(ctx, ImportPasted, []byte(`{"mcpServers":{"echo":{"command":"echo-mcp","args":["--imported"]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	h.ledger.persistErr = errors.New("disk full")
	if _, err := h.host.SaveHeldImport(ctx, token); err == nil {
		t.Fatal("the import saved without a durable pending record")
	}
	if config, _ := h.file.Read(); len(config.Servers) != 0 {
		t.Fatalf("servers = %+v; want mcp.json untouched", config.Servers)
	}
	if after, _ := h.ledger.LaunchApproval("echo"); after != tomb {
		t.Fatalf("record = %+v; want the tombstone %+v back", after, tomb)
	}
}

// TestRefusedImportKeepsTheTombstoneIdentity: an import whose program changed after the preview stays pending and keeps
// the identity the removed server had.
func TestRefusedImportKeepsTheTombstoneIdentity(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{"echo":{"command":"echo-mcp"}}}`)
	ctx := context.Background()
	h.overview("echo")
	if err := h.host.Remove(ctx, "echo"); err != nil {
		t.Fatal(err)
	}
	tomb, _ := h.ledger.LaunchApproval("echo")
	token, _, err := h.host.PreviewImportData(ctx, ImportPasted, []byte(`{"mcpServers":{"echo":{"command":"echo-mcp"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	h.programs.Replace(echoProgram)
	if _, err := h.host.SaveHeldImport(ctx, token); err != nil {
		t.Fatal(err)
	}
	if after, _ := h.ledger.LaunchApproval("echo"); !after.Pending || after.Identity != tomb.Identity {
		t.Fatalf("record = %+v; want pending with the tombstone's identity %q", after, tomb.Identity)
	}
}

// TestApproveRefusesAPlanWhoseTimeoutChangedSinceShown: the plan token names the timeout too.
func TestApproveRefusesAPlanWhoseTimeoutChangedSinceShown(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{"echo":{"command":"echo-mcp"}}}`)
	h.overview("echo")
	h.programs.Replace(echoProgram)
	shown := h.plan("echo").Fingerprint()
	h.files.Seed(testConfigPath, []byte(`{"mcpServers":{"echo":{"command":"echo-mcp","timeout":5}}}`))
	if err := h.host.Approve(context.Background(), "echo", shown); !errors.Is(err, ErrPlanChanged) {
		t.Fatalf("err = %v; want a timeout change since the question refused", err)
	}
}

// TestSaveImportDoesNotHoldTheHostLock: an import's file and keychain work runs without the lock calls and quit need.
func TestSaveImportDoesNotHoldTheHostLock(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{}}`)
	_, preview, err := h.host.PreviewImportData(context.Background(), ImportPasted, []byte(`{"mcpServers":{"a":{"command":"echo-mcp"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	h.host.mu.Lock()
	saved := make(chan error, 1)
	go func() { saved <- h.host.SaveImport(context.Background(), preview) }()
	select {
	case err := <-saved:
		h.host.mu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		h.host.mu.Unlock()
		t.Fatal("the import waited for the host lock")
	}
}

// TestQuitDeadlineIncludesTheWaitForTheLock: quit's deadline starts before it takes the host lock, so a lock held a while
// and a teardown that never ends together still return at the deadline.
func TestQuitDeadlineIncludesTheWaitForTheLock(t *testing.T) {
	quitWait, sessionEndWait = 400*time.Millisecond, 5*time.Second
	t.Cleanup(func() { quitWait, sessionEndWait = 15*time.Second, 10*time.Second })
	h := newHostHarness(t, `{"mcpServers":{"stuck":{"command":"stuck-mcp"}}}`)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	echo := newEchoServer()
	h.programs.Install("/usr/local/bin/stuck-mcp", func(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer, env map[string]string) {
		echo.main(ctx, stdin, stdout, stderr, env)
		<-release
	})
	h.approve("stuck")
	if _, err := h.host.Start(context.Background(), "stuck"); err != nil {
		t.Fatal(err)
	}
	h.host.mu.Lock()
	go func() {
		time.Sleep(300 * time.Millisecond)
		h.host.mu.Unlock()
	}()
	started := time.Now()
	h.host.RetireAll()
	if elapsed := time.Since(started); elapsed >= 650*time.Millisecond {
		t.Fatalf("quit took %s; want it bounded by one deadline that includes the lock wait", elapsed)
	}
}

// openLedger opens the durable ledger in dir as a launch of the app does, and returns what closes its store.
func openLedger(t *testing.T, dir string) (*StoreLedger, func()) {
	t.Helper()
	ports := real.NewPorts()
	st, err := store.Open(ports.FS, ports.Clock, dir)
	if err != nil {
		t.Fatal(err)
	}
	return OpenStoreLedger(st, ports.FS), func() { _ = st.Close() }
}

// TestCorruptOrDeletedLedgerTurnsFirstSightOff: a true first run allows first sight; a ledger quarantined as corrupt or
// deleted while its marker stays enters recovery, so no hand-added id is accepted until the user approves every one.
func TestCorruptOrDeletedLedgerTurnsFirstSightOff(t *testing.T) {
	for _, loss := range []string{"corrupt", "deleted"} {
		t.Run(loss, func(t *testing.T) {
			dir := t.TempDir()
			first, closeFirst := openLedger(t, dir)
			if !first.FirstSightAllowed() {
				t.Fatal("a true first run turned first sight off")
			}
			first.SetLaunchApproval(LaunchApproval{ServerID: "kept", Identity: "i", Fingerprint: "f"})
			if err := first.Persist(); err != nil {
				t.Fatal(err)
			}
			closeFirst()
			again, closeAgain := openLedger(t, dir)
			if !again.FirstSightAllowed() {
				t.Fatal("a later launch over an intact ledger turned first sight off")
			}
			closeAgain()
			path := filepath.Join(dir, LedgerDocumentName)
			if loss == "corrupt" {
				if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			lost, closeLost := openLedger(t, dir)
			if lost.FirstSightAllowed() {
				t.Fatalf("a %s ledger allowed first sight", loss)
			}
			h := newHostHarness(t, `{"mcpServers":{"echo":{"command":"echo-mcp"}}}`)
			h.host.deps.Ledger = lost
			if status := h.overview("echo").Status; status != StatusNeedsApproval {
				t.Fatalf("status = %s; want the hand-added server waiting for approval in recovery", status)
			}
			if err := h.host.Approve(context.Background(), "echo", h.plan("echo").Fingerprint()); err != nil {
				t.Fatal(err)
			}
			h.overview("echo")
			if err := lost.Persist(); err != nil {
				t.Fatal(err)
			}
			closeLost()
			recovered, closeRecovered := openLedger(t, dir)
			defer closeRecovered()
			if !recovered.FirstSightAllowed() {
				t.Fatal("recovery did not end once every server was approved")
			}
		})
	}
}
