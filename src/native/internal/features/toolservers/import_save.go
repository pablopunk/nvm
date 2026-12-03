package toolservers

import (
	"context"
	"errors"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// ErrImportStale means a server id of the preview was taken while the user looked at it.
var ErrImportStale = errors.New("the import preview is out of date")

// ImportStores are the stores an import writes: mcp.json, the keychain and the ledger.
type ImportStores struct {
	File     *ConfigFile
	Programs platform.LocalPrograms
	Keychain platform.Keychain
	Ledger   Ledger
}

// SaveImport writes the previewed servers to mcp.json, moves their literal secrets to the keychain and binds them,
// and approves each launch plan that is still the one the preview showed. A plan that changed since the preview is
// saved but not approved, so it shows "Changed since approval".
func SaveImport(ctx context.Context, stores ImportStores, preview ImportPreview) error {
	err := stores.File.Update(func(editor *ConfigEditor) error {
		for _, server := range preview.Servers {
			if editor.HasServer(server.ID) {
				return fmt.Errorf("%w: %q exists", ErrImportStale, server.ID)
			}
			editor.putServer(server.ID, server.entry)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, server := range preview.Servers {
		if err := activateImportedServer(ctx, stores, server); err != nil {
			return err
		}
	}
	return nil
}

func activateImportedServer(ctx context.Context, stores ImportStores, server ImportedServer) error {
	for _, secret := range server.MovedSecrets {
		reference := Reference{Kind: ReferenceSecret, Name: secret.Slot}
		if err := stores.Keychain.Set(KeychainService, keychainAccount(server.ID, reference), []byte(secret.value)); err != nil {
			return err
		}
	}
	if server.Plan == nil {
		return nil
	}
	current, err := BuildLaunchPlan(ctx, stores.Programs, server.Config)
	if err != nil || current.Fingerprint() != server.Plan.Fingerprint() {
		return nil
	}
	ApproveLaunch(stores.Ledger, current, ApprovedByImport)
	for _, secret := range server.MovedSecrets {
		if err := BindCredential(stores.Ledger, current, secret.Sink, Reference{Kind: ReferenceSecret, Name: secret.Slot}); err != nil {
			return err
		}
	}
	return nil
}
