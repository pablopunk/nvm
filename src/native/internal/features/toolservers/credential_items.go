package toolservers

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// KeychainService names every keychain item of a tool server credential. The account is "<server-id>/<slot>" for a
// secret and "<server-id>/env:<NAME>" for a bound environment variable.
const KeychainService = "Nevermind MCP"

// credentialItem is one keychain item: a credential value and the revision it was published under, written and read
// as one snapshot, so a binding can tell whether the value it was made for is the value it would lend.
type credentialItem struct {
	Revision string `json:"revision"`
	Value    string `json:"value"`
}

func keychainAccount(serverID string, reference Reference) string {
	if reference.Kind == ReferenceEnv {
		return serverID + "/env:" + reference.Name
	}
	return serverID + "/" + reference.Name
}

// publishCredentialItem writes value under a new revision and returns that revision.
func publishCredentialItem(keychain platform.Keychain, account string, value []byte) (string, error) {
	item := credentialItem{Revision: randomSuffix(), Value: string(value)}
	if err := writeCredentialItem(keychain, account, item); err != nil {
		return "", err
	}
	return item.Revision, nil
}

func writeCredentialItem(keychain platform.Keychain, account string, item credentialItem) error {
	encoded, err := json.Marshal(item)
	if err != nil {
		return err
	}
	return keychain.Set(KeychainService, account, encoded)
}

// readCredentialItem reads one snapshot. A missing or unreadable item needs a credential.
func readCredentialItem(keychain platform.Keychain, account string) (credentialItem, error) {
	encoded, err := keychain.Get(KeychainService, account)
	if errors.Is(err, platform.ErrNotFound) {
		return credentialItem{}, fmt.Errorf("%w: nothing is stored", ErrNeedsCredential)
	}
	if err != nil {
		return credentialItem{}, err
	}
	var item credentialItem
	if err := json.Unmarshal(encoded, &item); err != nil || item.Revision == "" {
		return credentialItem{}, fmt.Errorf("%w: the stored item is unreadable", ErrNeedsCredential)
	}
	return item, nil
}
