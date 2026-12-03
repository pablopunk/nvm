package toolservers

import "sync"

// ApprovalSource is who approved a launch plan.
type ApprovalSource string

// Approval sources: a prepared AI change the user allowed, a palette edit, a saved import, or a hand edit of
// mcp.json, which the watcher records as the user's own choice.
const (
	ApprovedByAIChange ApprovalSource = "ai-change"
	ApprovedInPalette  ApprovalSource = "palette"
	ApprovedByImport   ApprovalSource = "import"
	ApprovedByHandEdit ApprovalSource = "hand-edit"
)

// LaunchApproval is the approved launch fingerprint of one server. It is independent of credentials and grants.
type LaunchApproval struct {
	ServerID    string         `json:"serverId"`
	Fingerprint string         `json:"fingerprint"`
	Source      ApprovalSource `json:"source"`
}

// CredentialBinding lends one reference to one server, one launch fingerprint and one exact sink. A reference from
// another server, sink or fingerprint does not resolve. Revision changes every time the binding or its value is
// replaced; it is part of the generation and grant identity, so a rotated credential gets a fresh session and asks
// again instead of reusing what the old one was granted.
type CredentialBinding struct {
	ServerID    string    `json:"serverId"`
	Fingerprint string    `json:"fingerprint"`
	Sink        Sink      `json:"sink"`
	Reference   Reference `json:"reference"`
	Revision    string    `json:"revision"`
}

// Ledger keeps the host records of tool servers: launch approvals, credential bindings and grants. They live in the
// app store, never in mcp.json. The composition root supplies a durable ledger; MemoryLedger serves tests.
type Ledger interface {
	LaunchApproval(serverID string) (LaunchApproval, bool)
	SetLaunchApproval(approval LaunchApproval)
	CredentialBindings(serverID string) []CredentialBinding
	SetCredentialBindings(serverID string, bindings []CredentialBinding)
	Grants(serverID string) []Grant
	SetGrants(serverID string, grants []Grant)
	ImportJournal(nonce string) (ImportJournal, bool)
	SetImportJournal(journal ImportJournal)
	// SeenEntry is the hash of a server's mcp.json entry as the host last saw or wrote it. An entry whose hash moved
	// was edited by hand.
	SeenEntry(serverID string) (string, bool)
	SetSeenEntry(serverID, hash string)
	// ForgetServer drops every record of a removed server: its approval, bindings, grants and seen entry.
	ForgetServer(serverID string)
}

// ImportJournal is the progress of one import save, so a retry resumes where an attempt stopped: the revision each
// destination item had before mcp.json was written (or that it was absent), whether mcp.json was written, which
// revision each item was promoted to, and which servers were activated.
type ImportJournal struct {
	Nonce     string            `json:"nonce"`
	Expected  map[string]string `json:"expected"`
	Committed bool              `json:"committed"`
	Promoted  map[string]string `json:"promoted"`
	Activated map[string]bool   `json:"activated"`
}

// MemoryLedger is a Ledger in memory.
type MemoryLedger struct {
	mu        sync.Mutex
	approvals map[string]LaunchApproval
	bindings  map[string][]CredentialBinding
	grants    map[string][]Grant
	journals  map[string]ImportJournal
	seen      map[string]string
}

// NewMemoryLedger returns an empty ledger.
func NewMemoryLedger() *MemoryLedger {
	return &MemoryLedger{
		approvals: map[string]LaunchApproval{},
		bindings:  map[string][]CredentialBinding{},
		grants:    map[string][]Grant{},
		journals:  map[string]ImportJournal{},
		seen:      map[string]string{},
	}
}

func (l *MemoryLedger) LaunchApproval(serverID string) (LaunchApproval, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	approval, ok := l.approvals[serverID]
	return approval, ok
}

func (l *MemoryLedger) SetLaunchApproval(approval LaunchApproval) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.approvals[approval.ServerID] = approval
}

func (l *MemoryLedger) CredentialBindings(serverID string) []CredentialBinding {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]CredentialBinding(nil), l.bindings[serverID]...)
}

func (l *MemoryLedger) SetCredentialBindings(serverID string, bindings []CredentialBinding) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.bindings[serverID] = append([]CredentialBinding(nil), bindings...)
}

func (l *MemoryLedger) Grants(serverID string) []Grant {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Grant(nil), l.grants[serverID]...)
}

func (l *MemoryLedger) SetGrants(serverID string, grants []Grant) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.grants[serverID] = append([]Grant(nil), grants...)
}

func (l *MemoryLedger) ImportJournal(nonce string) (ImportJournal, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	journal, ok := l.journals[nonce]
	return journal, ok
}

func (l *MemoryLedger) SetImportJournal(journal ImportJournal) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.journals[journal.Nonce] = journal
}

func (l *MemoryLedger) SeenEntry(serverID string) (string, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	hash, ok := l.seen[serverID]
	return hash, ok
}

func (l *MemoryLedger) SetSeenEntry(serverID, hash string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seen[serverID] = hash
}

func (l *MemoryLedger) ForgetServer(serverID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.approvals, serverID)
	delete(l.bindings, serverID)
	delete(l.grants, serverID)
	delete(l.seen, serverID)
}
