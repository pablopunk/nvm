package toolservers

import (
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// ledgerMarkerName is written beside the ledger the first time it is created. A ledger that is missing while its
// marker exists was deleted, not never created.
const ledgerMarkerName = "tool-servers.initialized"

// openLedgerState tells a true first run from a ledger that was lost. On a true first run (no ledger, no marker) first
// sight is allowed and the marker is written. A ledger that was there and is now gone after loading (the store
// quarantined it as corrupt), or that is missing while its marker exists (deleted), enters recovery: every id in
// mcp.json then needs the user's explicit approval until each one has it (see endRecoveryWhenApproved). A ledger the
// store opened read-only allows no first sight at all.
func (l *StoreLedger) openLedgerState(files platform.FS) {
	path := l.doc.Path()
	marker := filepath.Join(filepath.Dir(path), ledgerMarkerName)
	existedBefore := pathExists(files, path)
	_, loadErr := l.doc.Load()
	if loadErr != nil || l.doc.ReadOnly() {
		l.unwritable = true
		return
	}
	quarantined := existedBefore && !pathExists(files, path)
	deleted := !existedBefore && pathExists(files, marker)
	if quarantined || deleted {
		l.write(func(d *LedgerDocument) { d.Recovering = true })
		if err := l.Persist(); err != nil {
			l.unwritable = true
		}
		logx.Default().Warn("toolservers.ledger.recovering", logx.F{"corrupt": quarantined, "deleted": deleted})
	}
	if !pathExists(files, marker) {
		if err := l.Persist(); err != nil {
			l.unwritable = true
		}
		_ = files.WriteFile(marker, []byte("1\n"), 0o600)
	}
}

func pathExists(files platform.FS, path string) bool {
	_, err := files.Lstat(path)
	return err == nil || !errors.Is(err, fs.ErrNotExist)
}
