package toolservers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// ErrImportStale means a server id of the preview was taken by something else while the user looked at it.
var ErrImportStale = errors.New("the import preview is out of date")

// ImportStores are the stores an import writes: mcp.json, the keychain and the ledger.
type ImportStores struct {
	File     *ConfigFile
	Programs platform.LocalPrograms
	Keychain platform.Keychain
	Ledger   Ledger
}

// SaveImport saves a preview in steps that each can be repeated: the literal secrets go to keychain items staged
// under the preview's own nonce; the servers go to mcp.json, where an entry this preview already wrote counts as
// written; each staged item then moves to its server's item; and each launch plan that is still the one the preview
// showed is approved, with every moved secret its plan uses bound to it. A failure at any step leaves a state that
// saving the same preview again completes. A secret in a field the transport ignores is still moved, never bound.
func SaveImport(ctx context.Context, stores ImportStores, preview ImportPreview) error {
	if err := checkImportStillFits(stores.File, preview); err != nil {
		return err
	}
	for _, server := range preview.Servers {
		if err := stageMovedSecrets(stores.Keychain, preview.nonce, server); err != nil {
			return err
		}
	}
	if err := stores.File.Update(func(editor *ConfigEditor) error { return writeImportedServers(editor, preview) }); err != nil {
		return err
	}
	for _, server := range preview.Servers {
		if err := promoteStagedSecrets(stores.Keychain, preview.nonce, server); err != nil {
			return err
		}
		if err := activateImportedServer(ctx, stores, server); err != nil {
			return err
		}
	}
	return nil
}

func checkImportStillFits(file *ConfigFile, preview ImportPreview) error {
	entries, err := file.serverEntries()
	if err != nil {
		return err
	}
	for _, server := range preview.Servers {
		if existing, taken := entries[server.ID]; taken && !sameEntry(existing, server.entry) {
			return fmt.Errorf("%w: %q exists", ErrImportStale, server.ID)
		}
	}
	return nil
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

func stageMovedSecrets(keychain platform.Keychain, nonce string, server ImportedServer) error {
	for _, secret := range server.MovedSecrets {
		account := stagedAccount(nonce, server.ID, secret.reference())
		if _, err := readCredentialItem(keychain, account); err == nil {
			continue
		}
		if _, err := publishCredentialItem(keychain, account, []byte(secret.value)); err != nil {
			return err
		}
	}
	return nil
}

// promoteStagedSecrets moves each staged item to the server's own item, keeping its revision. An item already moved
// by an earlier attempt is left as it is.
func promoteStagedSecrets(keychain platform.Keychain, nonce string, server ImportedServer) error {
	for _, secret := range server.MovedSecrets {
		staged := stagedAccount(nonce, server.ID, secret.reference())
		item, err := readCredentialItem(keychain, staged)
		if errors.Is(err, ErrNeedsCredential) {
			if _, final := readCredentialItem(keychain, keychainAccount(server.ID, secret.reference())); final == nil {
				continue
			}
		}
		if err != nil {
			return err
		}
		if err := writeCredentialItem(keychain, keychainAccount(server.ID, secret.reference()), item); err != nil {
			return err
		}
		if err := keychain.Delete(KeychainService, staged); err != nil {
			return err
		}
	}
	return nil
}

func activateImportedServer(ctx context.Context, stores ImportStores, server ImportedServer) error {
	if server.Plan == nil {
		return nil
	}
	current, err := BuildLaunchPlan(ctx, stores.Programs, server.Config)
	if err != nil || current.Fingerprint() != server.Plan.Fingerprint() {
		return nil
	}
	ApproveLaunch(stores.Ledger, current, ApprovedByImport)
	for _, secret := range server.MovedSecrets {
		if !planUsesReference(current, secret.Sink, secret.reference()) {
			continue
		}
		if err := BindCredential(stores.Ledger, stores.Keychain, current, secret.Sink, secret.reference()); err != nil {
			return err
		}
	}
	return nil
}
