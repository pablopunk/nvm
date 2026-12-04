package toolservers

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/store"
)

// folderSyncFailing is a file system whose folder syncs fail, as on a disk that cannot make a rename durable.
type folderSyncFailing struct {
	*fake.FS
	folder string
}

func (f folderSyncFailing) Sync(name string) error {
	if name == f.folder {
		return errors.New("folder sync failed")
	}
	return f.FS.Sync(name)
}

// TestLedgerPersistFailsWhenTheFolderCannotBeSynced: a pending import record is durable only when its folder is synced
// too, so Persist reports a failed folder sync and the import aborts on it.
func TestLedgerPersistFailsWhenTheFolderCannotBeSynced(t *testing.T) {
	if os.PathSeparator == '\\' {
		t.Skip("Windows cannot sync a folder; its file system journals the rename")
	}
	const dir = "/data/tool-servers"
	files := folderSyncFailing{FS: fake.NewFS(), folder: dir}
	st, err := store.Open(files, fake.NewClock(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ledger := OpenStoreLedger(st, files)
	ledger.SetLaunchApproval(LaunchApproval{ServerID: "x", Pending: true})
	if err := ledger.Persist(); err == nil {
		t.Fatal("Persist succeeded although the folder sync failed")
	}
}

// TestExistingLedgerGetsItsMarkerBeforeLoading: a ledger on disk without a marker gets one before the store loads it,
// so a corrupt ledger moved aside by that load can never look like a first run on the next launch.
func TestExistingLedgerGetsItsMarkerBeforeLoading(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, LedgerDocumentName), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	lost, closeLost := openLedger(t, dir)
	if lost.FirstSightAllowed() {
		t.Fatal("a corrupt ledger allowed first sight")
	}
	if _, err := os.Stat(filepath.Join(dir, ledgerMarkerName)); err != nil {
		t.Fatalf("no marker after opening an existing ledger: %v", err)
	}
	closeLost()
	if err := os.Remove(filepath.Join(dir, LedgerDocumentName)); err != nil {
		t.Fatal(err)
	}
	again, closeAgain := openLedger(t, dir)
	defer closeAgain()
	if again.FirstSightAllowed() {
		t.Fatal("a ledger lost after its marker was written looked like a first run")
	}
}

// TestRecoveryEndsOnlyWhenEveryCurrentPlanIsApproved: an empty or missing config never ends recovery, and neither does
// an approval of an earlier plan; approving each server's current plan does.
func TestRecoveryEndsOnlyWhenEveryCurrentPlanIsApproved(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{}}`)
	h.ledger.recovering = true
	if _, err := h.host.Overview(context.Background()); err != nil {
		t.Fatal(err)
	}
	if h.ledger.FirstSightAllowed() {
		t.Fatal("an empty config ended recovery")
	}
	h.files.Seed(testConfigPath, []byte(`{"mcpServers":{"echo":{"command":"echo-mcp"}}}`))
	ApproveLaunch(h.ledger, h.plan("echo"), ApprovedInPalette)
	h.programs.Replace(echoProgram)
	h.overview("echo")
	if h.ledger.FirstSightAllowed() {
		t.Fatal("an approval of an earlier plan ended recovery")
	}
	if err := h.host.Approve(context.Background(), "echo", h.token("echo")); err != nil {
		t.Fatal(err)
	}
	h.overview("echo")
	if !h.ledger.FirstSightAllowed() {
		t.Fatal("recovery did not end once the current plan was approved")
	}
}

// rotatingKeychain rotates a credential the moment an import compares the destination it is about to promote to.
type rotatingKeychain struct {
	*fake.Keychain
	account string
	gets    atomic.Int32
	rotate  func()
	once    sync.Once
}

func (k *rotatingKeychain) Get(service, account string) ([]byte, error) {
	if account == k.account && k.gets.Add(1) == 2 {
		k.once.Do(func() {
			go k.rotate()
			time.Sleep(100 * time.Millisecond)
		})
	}
	return k.Keychain.Get(service, account)
}

// TestImportPromotionNeverOverwritesACredentialTypedMeanwhile: a credential the user types while an import promotes its
// moved secret either lands before the import's compare (and the import stands down) or after its write; the user's
// value always survives.
func TestImportPromotionNeverOverwritesACredentialTypedMeanwhile(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{}}`)
	ctx := context.Background()
	_, preview, err := h.host.PreviewImportData(ctx, ImportPasted, []byte(`{"mcpServers":{"gh":{"command":"echo-mcp","env":{"GITHUB_TOKEN":"literal-from-import"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	moved := preview.Servers[0].MovedSecrets[0]
	keychain := &rotatingKeychain{Keychain: h.keychain, account: keychainAccount("gh", moved.reference())}
	rotated := make(chan error, 1)
	keychain.rotate = func() {
		plan := h.plan("gh")
		rotated <- h.host.RotateCredential(plan, moved.Sink, moved.reference(), []byte("typed-by-user"))
	}
	h.host.deps.Keychain = keychain
	if err := h.host.SaveImport(ctx, preview); err != nil {
		t.Fatal(err)
	}
	if err := <-rotated; err != nil {
		t.Fatal(err)
	}
	item, err := readCredentialItem(h.keychain, keychainAccount("gh", moved.reference()))
	if err != nil || item.Value != "typed-by-user" {
		t.Fatalf("item = %+v, %v; want the value the user typed", item, err)
	}
}

// TestOpenCredentialPromptRefusesATimeoutChangedBeforeSubmit: the prompt keeps the row's token, timeout included, and
// stores nothing when the timeout changed while it was open.
func TestOpenCredentialPromptRefusesATimeoutChangedBeforeSubmit(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	ctx := context.Background()
	h.approve("echo")
	target, err := h.host.OpenSecretEntry(ctx, "echo", h.token("echo"), tokenReference)
	if err != nil {
		t.Fatal(err)
	}
	h.files.Seed(testConfigPath, []byte(`{"mcpServers":{"echo":{"command":"echo-mcp","args":["--stdio"],"env":{"MODE":"test","ECHO_TOKEN":"${secret:token}"},"timeout":5}}}`))
	if err := h.host.StoreSecret(ctx, target, []byte("typed")); !errors.Is(err, ErrChangedDuringEntry) {
		t.Fatalf("err = %v; want the timeout change refused", err)
	}
}

// markerFailing is a file system where the ledger's marker cannot be written.
type markerFailing struct {
	*fake.FS
}

func (m markerFailing) WriteFile(name string, data []byte, perm fs.FileMode) error {
	if filepath.Base(name) == ledgerMarkerName {
		return errors.New("read-only folder")
	}
	return m.FS.WriteFile(name, data, perm)
}

// TestLedgerIsSealedWhenItsMarkerCannotBeWritten: an existing ledger whose marker cannot be written is never loaded, so
// a corrupt one is not moved aside, and it fails closed with no first sight.
func TestLedgerIsSealedWhenItsMarkerCannotBeWritten(t *testing.T) {
	const dir = "/data/tool-servers"
	files := markerFailing{FS: fake.NewFS()}
	ledgerPath := filepath.Join(dir, LedgerDocumentName)
	files.Seed(ledgerPath, []byte("{not json"))
	st, err := store.Open(files, fake.NewClock(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ledger := OpenStoreLedger(st, files)
	if ledger.FirstSightAllowed() {
		t.Fatal("a sealed ledger allowed first sight")
	}
	if data, err := files.ReadFile(ledgerPath); err != nil || string(data) != "{not json" {
		t.Fatalf("ledger = %q, %v; want it left exactly where it was", data, err)
	}
	ledger.SetLaunchApproval(LaunchApproval{ServerID: "x", Identity: "i", Fingerprint: "f"})
	if _, ok := ledger.LaunchApproval("x"); ok || ledger.Persist() == nil {
		t.Fatal("a sealed ledger kept a record")
	}
}

// TestHandEditDuringRecoveryIsNotAccepted: in recovery a hand edit of an approved server is not accepted; it needs the
// user's explicit approval like every other server.
func TestHandEditDuringRecoveryIsNotAccepted(t *testing.T) {
	h := newHostHarness(t, `{"mcpServers":{"echo":{"command":"echo-mcp"}}}`)
	h.approve("echo")
	h.ledger.recovering = true
	h.files.Seed(testConfigPath, []byte(`{"mcpServers":{"echo":{"command":"echo-mcp","args":["--other"]}}}`))
	if status := h.overview("echo").Status; status != StatusChanged {
		t.Fatalf("status = %s; want the edit waiting for explicit approval", status)
	}
	if _, err := h.host.Start(context.Background(), "echo"); !errors.Is(err, ErrChangedSinceApproval) {
		t.Fatalf("start = %v; want the unaccepted edit refused", err)
	}
}

// blockingKeychain holds every write until released, or fails it.
type blockingKeychain struct {
	*fake.Keychain
	entered chan struct{}
	release chan error
}

func (k *blockingKeychain) Set(service, account string, value []byte) error {
	k.entered <- struct{}{}
	if err := <-k.release; err != nil {
		return err
	}
	return k.Keychain.Set(service, account, value)
}

// TestRotationBlocksStartsWithoutHoldingTheHostLock: while a rotation writes the keychain, the host lock is free (a
// start answers at once) and no start can use the old value; after the write the new value is used, and a failed write
// leaves the old one working.
func TestRotationBlocksStartsWithoutHoldingTheHostLock(t *testing.T) {
	h := newHostHarness(t, echoConfig)
	h.readyEcho()
	ctx := context.Background()
	keychain := &blockingKeychain{Keychain: h.keychain, entered: make(chan struct{}), release: make(chan error)}
	h.host.deps.Keychain = keychain
	plan := h.plan("echo")
	for _, outcome := range []error{nil, errors.New("keychain locked")} {
		rotated := make(chan error, 1)
		go func() { rotated <- h.host.RotateCredential(plan, tokenSink, tokenReference, []byte("t2")) }()
		<-keychain.entered
		started := make(chan error, 1)
		go func() { _, err := h.host.Start(ctx, "echo"); started <- err }()
		select {
		case err := <-started:
			if !errors.Is(err, ErrCredentialRotating) {
				t.Fatalf("start during rotation = %v; want it refused", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("a start waited for the keychain write: the host lock was held")
		}
		keychain.release <- outcome
		if err := <-rotated; (err != nil) != (outcome != nil) {
			t.Fatalf("rotate = %v; want %v", err, outcome)
		}
		h.host.deps.Keychain = h.keychain
		if _, err := h.host.Start(ctx, "echo"); err != nil {
			t.Fatalf("start after the rotation = %v", err)
		}
		h.host.deps.Keychain = keychain
	}
	starts := h.programs.Starts()
	if last := starts[len(starts)-1]; last.Env["ECHO_TOKEN"] != "t2" {
		t.Fatalf("last start used %q; want the rotated value kept after the failed rotation", last.Env["ECHO_TOKEN"])
	}
}
