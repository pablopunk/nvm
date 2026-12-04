package toolservers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// ErrImportStale means a server id of the preview was taken by something else while the user looked at it.
var ErrImportStale = errors.New("the import preview is out of date")

// SaveImport saves a preview as one journaled transaction of the host. Before the first keychain write it validates
// every sink name and that the merged mcp.json stays within MaxConfigBytes. Then, each step recorded in the preview's
// journal: literal secrets go to keychain items staged under the preview's nonce; the servers go to mcp.json; each
// staged item moves to its server's item, once, so a retry never overwrites a value that changed after the move; and
// each launch plan that is still the one the preview showed is approved, with the moved secrets its plan uses bound.
// A failure at any step leaves a state that saving the same preview again completes.
func (h *Host) SaveImport(ctx context.Context, preview ImportPreview) error {
	h.importMu.Lock()
	defer h.importMu.Unlock()
	journal := h.importJournal(preview.nonce)
	if !journal.Committed {
		if err := h.validateImport(preview); err != nil {
			return err
		}
		if err := h.stageImportSecrets(preview); err != nil {
			return err
		}
		if err := h.recordExpectedDestinations(preview, journal); err != nil {
			return err
		}
		previous, err := markImportPending(h.deps.Ledger, preview)
		if err != nil {
			return fmt.Errorf("the import could not record its servers durably, so nothing was written: %w", err)
		}
		if err := h.deps.File.Update(func(editor *ConfigEditor) error { return writeImportedServers(editor, preview) }); err != nil {
			restorePending(h.deps.Ledger, previous)
			return err
		}
		journal.Committed = true
		h.deps.Ledger.SetImportJournal(journal)
	}
	for _, server := range preview.Servers {
		if err := h.promoteImportSecrets(preview.nonce, server, journal); err != nil {
			return err
		}
		if err := h.activateImportedServer(ctx, server, journal); err != nil {
			return err
		}
	}
	return nil
}

func (h *Host) importJournal(nonce string) ImportJournal {
	stored, _ := h.deps.Ledger.ImportJournal(nonce)
	journal := ImportJournal{
		Nonce: nonce, Committed: stored.Committed, Expected: map[string]string{}, Promoted: map[string]string{},
		Activated: map[string]bool{},
	}
	for key, revision := range stored.Expected {
		journal.Expected[key] = revision
	}
	for key, revision := range stored.Promoted {
		journal.Promoted[key] = revision
	}
	for id, done := range stored.Activated {
		journal.Activated[id] = done
	}
	return journal
}

// validateImport refuses, before anything is written, a preview whose ids were taken, whose sinks are not valid
// names, or whose servers would make mcp.json larger than Read accepts.
func (h *Host) validateImport(preview ImportPreview) error {
	entries, err := h.deps.File.serverEntries()
	if err != nil {
		return err
	}
	for _, server := range preview.Servers {
		if existing, taken := entries[server.ID]; taken && !sameEntry(existing, server.entry) {
			return fmt.Errorf("%w: %q exists", ErrImportStale, server.ID)
		}
		if err := validateServerSinks(server); err != nil {
			return err
		}
	}
	return h.deps.File.checkFits(func(editor *ConfigEditor) error { return writeImportedServers(editor, preview) })
}

func writeImportedServers(editor *ConfigEditor, preview ImportPreview) error {
	for _, server := range preview.Servers {
		if existing, taken := editor.doc.entries[server.ID]; taken {
			if !sameEntry(existing, server.entry) {
				return fmt.Errorf("%w: %q exists", ErrImportStale, server.ID)
			}
			continue
		}
		editor.putServer(server.ID, server.entry)
	}
	return nil
}

func sameEntry(a, b json.RawMessage) bool {
	var compactA, compactB bytes.Buffer
	if json.Compact(&compactA, a) != nil || json.Compact(&compactB, b) != nil {
		return false
	}
	return bytes.Equal(compactA.Bytes(), compactB.Bytes())
}

func stagedAccount(nonce, serverID string, reference Reference) string {
	return "import/" + nonce + "/" + keychainAccount(serverID, reference)
}

func journalKey(serverID string, secret MovedSecret) string {
	return serverID + "/" + secret.Slot
}

func (h *Host) stageImportSecrets(preview ImportPreview) error {
	for _, server := range preview.Servers {
		for _, secret := range server.MovedSecrets {
			account := stagedAccount(preview.nonce, server.ID, secret.reference())
			if _, err := readCredentialItem(h.deps.Keychain, account); err == nil {
				continue
			}
			if _, err := publishCredentialItem(h.deps.Keychain, account, []byte(secret.value)); err != nil {
				return err
			}
		}
	}
	return nil
}

// absentDestination is the expected revision of a destination item that did not exist before the commit, and
// supersededPromotion the promoted mark of an item that changed after it, which the import leaves alone.
const (
	absentDestination   = "absent"
	supersededPromotion = "superseded"
)

// recordExpectedDestinations notes, before mcp.json is written, the revision each destination item has, so a later
// promotion can tell whether someone changed the item in between.
func (h *Host) recordExpectedDestinations(preview ImportPreview, journal ImportJournal) error {
	for _, server := range preview.Servers {
		for _, secret := range server.MovedSecrets {
			revision, err := h.destinationRevision(server.ID, secret)
			if err != nil {
				return err
			}
			journal.Expected[journalKey(server.ID, secret)] = revision
		}
	}
	h.deps.Ledger.SetImportJournal(journal)
	return nil
}

func (h *Host) destinationRevision(serverID string, secret MovedSecret) (string, error) {
	item, err := readCredentialItem(h.deps.Keychain, keychainAccount(serverID, secret.reference()))
	if errors.Is(err, ErrNeedsCredential) {
		return absentDestination, nil
	}
	if err != nil {
		return "", err
	}
	return item.Revision, nil
}

// promoteImportSecrets moves each staged item to the server's own item and records the revision it moved, then
// drops the staged item. A secret the journal already shows as moved is never written again, and an item whose
// revision is no longer the one noted before the commit, such as one the user rotated after a failed attempt, is
// left as it is.
func (h *Host) promoteImportSecrets(nonce string, server ImportedServer, journal ImportJournal) error {
	for _, secret := range server.MovedSecrets {
		key := journalKey(server.ID, secret)
		if journal.Promoted[key] != "" {
			continue
		}
		staged := stagedAccount(nonce, server.ID, secret.reference())
		revision, superseded, err := h.promoteStagedItem(server.ID, secret, staged, journal.Expected[key])
		if err != nil {
			return err
		}
		if superseded {
			journal.Promoted[key] = supersededPromotion
			h.deps.Ledger.SetImportJournal(journal)
			_ = h.deps.Keychain.Delete(KeychainService, staged)
			continue
		}
		journal.Promoted[key] = revision
		h.deps.Ledger.SetImportJournal(journal)
		if err := h.deps.Keychain.Delete(KeychainService, staged); err != nil {
			return err
		}
	}
	return nil
}

func (h *Host) activateImportedServer(ctx context.Context, server ImportedServer, journal ImportJournal) error {
	if server.Plan == nil || journal.Activated[server.ID] {
		return nil
	}
	current, err := BuildLaunchPlan(ctx, h.deps.Programs, server.Config)
	if err == nil && current.Fingerprint() == server.Plan.Fingerprint() {
		ApproveLaunch(h.deps.Ledger, current, ApprovedByImport)
		for _, secret := range server.MovedSecrets {
			if !planUsesReference(current, secret.Sink, secret.reference()) {
				continue
			}
			if err := BindCredential(h.deps.Ledger, h.deps.Keychain, current, secret.Sink, secret.reference()); err != nil {
				return err
			}
		}
	}
	journal.Activated[server.ID] = true
	h.deps.Ledger.SetImportJournal(journal)
	return nil
}

// validateServerSinks checks every sink name of a server, literal and moved, before anything is written.
func validateServerSinks(server ImportedServer) error {
	for name := range server.Config.Env {
		if err := validSinkName(Sink{Kind: SinkEnv, Name: name}); err != nil {
			return err
		}
	}
	for name := range server.Config.Headers {
		if err := validSinkName(Sink{Kind: SinkHeader, Name: name}); err != nil {
			return err
		}
	}
	for _, secret := range server.MovedSecrets {
		if err := validSinkName(secret.Sink); err != nil {
			return err
		}
	}
	return nil
}

// promoteStagedItem moves a staged secret to its server's item unless that item changed since the import recorded it,
// as one compare-and-swap under the credential lock, so a credential the user typed meanwhile is never overwritten.
func (h *Host) promoteStagedItem(serverID string, secret MovedSecret, staged, expected string) (revision string, superseded bool, err error) {
	h.credentialMu.Lock()
	defer h.credentialMu.Unlock()
	current, err := h.destinationRevision(serverID, secret)
	if err != nil {
		return "", false, err
	}
	if current != expected {
		return "", true, nil
	}
	item, err := readCredentialItem(h.deps.Keychain, staged)
	if err != nil {
		return "", false, err
	}
	if err := writeCredentialItem(h.deps.Keychain, keychainAccount(serverID, secret.reference()), item); err != nil {
		return "", false, err
	}
	return item.Revision, false, nil
}
