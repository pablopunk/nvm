package toolservers

import (
	"maps"
	"slices"
	"sync"
)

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
	ServerID string `json:"serverId"`
	// Identity is the approved program identity (LaunchPlan.IdentityFingerprint); only an explicit approval writes it.
	Identity string `json:"identity"`
	// Fingerprint is the accepted plan (LaunchPlan.Fingerprint), with that identity. For a pending import it is the plan
	// the preview showed.
	Fingerprint string         `json:"fingerprint"`
	Source      ApprovalSource `json:"source"`
	// Pending marks an id an import is writing: it waits for the import's explicit approval and is never accepted on
	// first sight.
	Pending bool `json:"pending,omitempty"`
	// Removed marks the tombstone of a removed server: it keeps the identity that was approved, so a re-add of the same
	// program is accepted and any other needs approval.
	Removed bool `json:"removed,omitempty"`
	// Revision is new on every explicit approval and every accepted change of the plan, even back to an earlier one, so
	// a credential bound to an approval (an OAuth sign-in) never survives an edit or a re-approval.
	Revision string `json:"revision,omitempty"`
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
	// Config, for a sign-in, is the approval and config it was made under (oauthConfigKey): any edit or re-approval
	// since makes the binding stale.
	Config string `json:"config,omitempty"`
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
	// GrantedServers lists every server id that has grants, whether or not mcp.json still names it.
	GrantedServers() []string
	ImportJournal(nonce string) (ImportJournal, bool)
	SetImportJournal(journal ImportJournal)
	// RemoveLaunchApproval drops the approval record of a server, as an import that failed before writing does for an id
	// it had marked pending and that had no record before.
	RemoveLaunchApproval(serverID string)
	// Persist writes every change durably now (synced to disk). An import calls it before it replaces mcp.json.
	Persist() error
	// FirstSightAllowed reports whether a server id with no record may be accepted on first sight. It is false while
	// the ledger recovers from being corrupt or deleted (see StoreLedger), until EndRecovery.
	FirstSightAllowed() bool
	EndRecovery()
	// ForgetServer drops the bindings and grants of a removed server and leaves a tombstone of its approval (see
	// LaunchApproval.Removed), so the id is never accepted on first sight again.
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
	// recovering and persistErr let tests put the ledger in recovery and make Persist fail.
	recovering bool
	persistErr error
}

// NewMemoryLedger returns an empty ledger.
func NewMemoryLedger() *MemoryLedger {
	return &MemoryLedger{
		approvals: map[string]LaunchApproval{},
		bindings:  map[string][]CredentialBinding{},
		grants:    map[string][]Grant{},
		journals:  map[string]ImportJournal{},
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

func (l *MemoryLedger) GrantedServers() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Sorted(maps.Keys(l.grants))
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

func (l *MemoryLedger) ForgetServer(serverID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if approval, ok := l.approvals[serverID]; ok {
		l.approvals[serverID] = tombstone(approval)
	}
	delete(l.bindings, serverID)
	delete(l.grants, serverID)
}

// tombstone is what is kept of a removed server's approval: the identity it had, accepting nothing.
func tombstone(approval LaunchApproval) LaunchApproval {
	return LaunchApproval{ServerID: approval.ServerID, Identity: approval.Identity, Removed: true}
}

func (l *MemoryLedger) RemoveLaunchApproval(serverID string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.approvals, serverID)
}

func (l *MemoryLedger) Persist() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.persistErr
}

func (l *MemoryLedger) FirstSightAllowed() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return !l.recovering
}

func (l *MemoryLedger) EndRecovery() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.recovering = false
}
