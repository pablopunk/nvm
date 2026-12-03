package toolservers

import (
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/store"
)

// LedgerDocumentName is the app store document that keeps the tool server records.
const LedgerDocumentName = "tool-servers.json"

// LedgerDocument is the stored form of the ledger: launch approvals, credential bindings, grants, import journals and
// the hash of each mcp.json entry the host last saw. It never holds a credential value.
type LedgerDocument struct {
	Approvals map[string]LaunchApproval      `json:"approvals,omitempty"`
	Bindings  map[string][]CredentialBinding `json:"bindings,omitempty"`
	Grants    map[string][]Grant             `json:"grants,omitempty"`
	Journals  map[string]ImportJournal       `json:"journals,omitempty"`
	Seen      map[string]string              `json:"seen,omitempty"`
}

// StoreLedger is the durable Ledger of the app, one store document. Reads see the document as loaded; a write the
// store refuses (a newer build owns the file) is logged and leaves the records as they were, so nothing starts on an
// approval that was not kept.
type StoreLedger struct {
	doc *store.Collection[LedgerDocument]
}

// OpenStoreLedger registers the ledger document in st.
func OpenStoreLedger(st *store.Store) *StoreLedger {
	return &StoreLedger{doc: store.Doc(st, LedgerDocumentName, 1, func() LedgerDocument { return LedgerDocument{} })}
}

func (l *StoreLedger) read() LedgerDocument {
	document, _ := l.doc.Load()
	return document
}

func (l *StoreLedger) write(change func(*LedgerDocument)) {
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

func (l *StoreLedger) SeenEntry(serverID string) (string, bool) {
	hash, ok := l.read().Seen[serverID]
	return hash, ok
}

func (l *StoreLedger) SetSeenEntry(serverID, hash string) {
	l.write(func(d *LedgerDocument) {
		if d.Seen == nil {
			d.Seen = map[string]string{}
		}
		d.Seen[serverID] = hash
	})
}

func (l *StoreLedger) ForgetServer(serverID string) {
	l.write(func(d *LedgerDocument) {
		delete(d.Approvals, serverID)
		delete(d.Bindings, serverID)
		delete(d.Grants, serverID)
		delete(d.Seen, serverID)
	})
}
