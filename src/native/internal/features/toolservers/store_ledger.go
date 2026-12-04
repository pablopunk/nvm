package toolservers

import (
	"maps"
	"slices"

	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/store"
)

// LedgerDocumentName is the app store document that keeps the tool server records.
const LedgerDocumentName = "tool-servers.json"

// LedgerDocument is the stored form of the ledger: launch approvals, credential bindings, grants and import journals.
// It never holds a credential value.
type LedgerDocument struct {
	Approvals map[string]LaunchApproval      `json:"approvals,omitempty"`
	Bindings  map[string][]CredentialBinding `json:"bindings,omitempty"`
	Grants    map[string][]Grant             `json:"grants,omitempty"`
	Journals  map[string]ImportJournal       `json:"journals,omitempty"`
	Epochs    map[string]CredentialEpoch     `json:"epochs,omitempty"`
	// Recovering is set while the ledger recovers from being corrupt or deleted: no id is accepted on first sight.
	Recovering bool `json:"recovering,omitempty"`
}

// StoreLedger is the durable Ledger of the app, one store document. Reads see the document as loaded; a write the
// store refuses (a newer build owns the file) is logged and leaves the records as they were, so nothing starts on an
// approval that was not kept.
type StoreLedger struct {
	doc *store.Collection[LedgerDocument]
	// unwritable is set when the document opened read-only: no first sight, since nothing it accepted would be kept.
	unwritable bool
	// sealed is set when an existing ledger's marker could not be written: the ledger file is never loaded, so the store
	// cannot quarantine or move it, and the ledger fails closed in memory with no records, no writes and no first sight.
	sealed bool
}

// OpenStoreLedger registers the ledger document in st and decides whether first sight is allowed (see openLedgerState).
func OpenStoreLedger(st *store.Store, files platform.FS) *StoreLedger {
	ledger := &StoreLedger{doc: store.Doc(st, LedgerDocumentName, 1, func() LedgerDocument { return LedgerDocument{} })}
	ledger.openLedgerState(files)
	return ledger
}

func (l *StoreLedger) read() LedgerDocument {
	if l.sealed {
		return LedgerDocument{Recovering: true}
	}
	document, _ := l.doc.Load()
	return document
}

func (l *StoreLedger) write(change func(*LedgerDocument)) {
	if l.sealed {
		logx.Default().Warn("toolservers.ledger.sealed", nil)
		return
	}
	if err := l.doc.Update(change); err != nil {
		logx.Default().Warn("toolservers.ledger.write_refused", logx.F{"error": err.Error()})
	}
}

func (l *StoreLedger) LaunchApproval(serverID string) (LaunchApproval, bool) {
	approval, ok := l.read().Approvals[serverID]
	return approval, ok
}

func (l *StoreLedger) SetLaunchApproval(approval LaunchApproval) {
	l.write(func(d *LedgerDocument) {
		if d.Approvals == nil {
			d.Approvals = map[string]LaunchApproval{}
		}
		d.Approvals[approval.ServerID] = approval
	})
}

func (l *StoreLedger) CredentialBindings(serverID string) []CredentialBinding {
	return l.read().Bindings[serverID]
}

func (l *StoreLedger) SetCredentialBindings(serverID string, bindings []CredentialBinding) {
	l.write(func(d *LedgerDocument) {
		if d.Bindings == nil {
			d.Bindings = map[string][]CredentialBinding{}
		}
		d.Bindings[serverID] = append([]CredentialBinding(nil), bindings...)
	})
}

func (l *StoreLedger) Grants(serverID string) []Grant {
	return l.read().Grants[serverID]
}

func (l *StoreLedger) SetGrants(serverID string, grants []Grant) {
	l.write(func(d *LedgerDocument) {
		if d.Grants == nil {
			d.Grants = map[string][]Grant{}
		}
		d.Grants[serverID] = append([]Grant(nil), grants...)
	})
}

func (l *StoreLedger) GrantedServers() []string {
	return slices.Sorted(maps.Keys(l.read().Grants))
}

func (l *StoreLedger) ImportJournal(nonce string) (ImportJournal, bool) {
	journal, ok := l.read().Journals[nonce]
	return journal, ok
}

func (l *StoreLedger) SetImportJournal(journal ImportJournal) {
	l.write(func(d *LedgerDocument) {
		if d.Journals == nil {
			d.Journals = map[string]ImportJournal{}
		}
		d.Journals[journal.Nonce] = journal
	})
}

func (l *StoreLedger) ForgetServer(serverID string) {
	l.write(func(d *LedgerDocument) {
		if approval, ok := d.Approvals[serverID]; ok {
			d.Approvals[serverID] = tombstone(approval)
		}
		delete(d.Bindings, serverID)
		delete(d.Grants, serverID)
	})
}

func (l *StoreLedger) CredentialEpoch(serverID string) CredentialEpoch {
	return l.read().Epochs[serverID]
}

// AdvanceCredentialEpoch advances the epoch in one update of the document. A write the store refuses leaves the epoch
// as it was, and the returned value is the one kept.
func (l *StoreLedger) AdvanceCredentialEpoch(serverID, entryHash string) uint64 {
	l.write(func(d *LedgerDocument) {
		if d.Epochs == nil {
			d.Epochs = map[string]CredentialEpoch{}
		}
		d.Epochs[serverID] = advancedEpoch(d.Epochs[serverID], entryHash)
	})
	return l.CredentialEpoch(serverID).Epoch
}

func (l *StoreLedger) RemoveLaunchApproval(serverID string) {
	l.write(func(d *LedgerDocument) { delete(d.Approvals, serverID) })
}

// Persist saves the document now: written to a synced temporary file, renamed over the old one, and its folder synced.
func (l *StoreLedger) Persist() error {
	if l.sealed {
		return errLedgerSealed
	}
	return l.doc.SaveDurable()
}

func (l *StoreLedger) FirstSightAllowed() bool {
	return !l.sealed && !l.unwritable && !l.read().Recovering
}

func (l *StoreLedger) EndRecovery() {
	l.write(func(d *LedgerDocument) { d.Recovering = false })
}
