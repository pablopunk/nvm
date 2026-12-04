package toolservers

import (
	"errors"
	"io/fs"
	"path/filepath"
	"runtime"

	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// ledgerMarkerName is written beside the ledger once the ledger exists. A ledger that is missing while its marker exists
// was lost (corrupt or deleted), not never created.
const ledgerMarkerName = "tool-servers.initialized"

// openLedgerState tells a true first run from a ledger that was lost.
//
//   - No ledger and no marker is a true first run: first sight is allowed, the empty ledger is persisted, then the
//     marker is written.
//   - A ledger on disk gets its marker written and synced before the store loads it, so a crash while the store
//     quarantines a corrupt ledger can never leave "no ledger and no marker" behind.
//   - A ledger that was there and is gone after loading (quarantined as corrupt), or that is missing while its marker
//     exists (deleted), enters recovery: every id in mcp.json needs the user's explicit approval until each has one
//     (see endRecoveryWhenApproved).
//   - When an existing ledger's marker cannot be written, the ledger is sealed: it is never loaded (so the store cannot
//     quarantine or move it) and fails closed in memory, with no records and no first sight. A ledger opened
//     read-only also keeps first sight off.
func (l *StoreLedger) openLedgerState(files platform.FS) {
	path := l.doc.Path()
	marker := filepath.Join(filepath.Dir(path), ledgerMarkerName)
	existedBefore := pathExists(files, path)
	markerKnown := pathExists(files, marker)
	if existedBefore && !markerKnown && writeMarker(files, marker) != nil {
		l.sealed = true
		logx.Default().Warn("toolservers.ledger.sealed", logx.F{"reason": "marker not written"})
		return
	}
	markerKnown = markerKnown || existedBefore
	_, loadErr := l.doc.Load()
	if loadErr != nil || l.doc.ReadOnly() {
		l.unwritable = true
		return
	}
	quarantined := existedBefore && !pathExists(files, path)
	deleted := !existedBefore && markerKnown
	if quarantined || deleted {
		l.enterRecovery(quarantined, deleted)
	}
	if !existedBefore && !markerKnown {
		if err := l.Persist(); err != nil {
			l.unwritable = true
			return
		}
		if err := writeMarker(files, marker); err != nil {
			l.enterRecovery(false, false)
		}
	}
}

func (l *StoreLedger) enterRecovery(corrupt, deleted bool) {
	l.write(func(d *LedgerDocument) { d.Recovering = true })
	if err := l.Persist(); err != nil {
		l.unwritable = true
	}
	logx.Default().Warn("toolservers.ledger.recovering", logx.F{"corrupt": corrupt, "deleted": deleted})
}

// writeMarker writes the marker and syncs it and its folder. Windows cannot sync a folder; its file system journals the
// new name, so there the folder sync is not required.
func writeMarker(files platform.FS, marker string) error {
	if err := files.WriteFile(marker, []byte("1\n"), 0o600); err != nil {
		return err
	}
	if err := files.Sync(marker); err != nil {
		return err
	}
	if err := files.Sync(filepath.Dir(marker)); err != nil && runtime.GOOS != "windows" {
		return err
	}
	return nil
}

func pathExists(files platform.FS, path string) bool {
	_, err := files.Lstat(path)
	return err == nil || !errors.Is(err, fs.ErrNotExist)
}

// errLedgerSealed is the refusal of a sealed ledger's writes.
var errLedgerSealed = errors.New("the MCP server records are sealed because their marker could not be written")
