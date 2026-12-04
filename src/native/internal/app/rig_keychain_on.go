//go:build automation

package app

import (
	"sync"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// rigMemoryKeychainEnv asks an automation build for a keychain in memory. The rig image has no Secret Service, so a
// journey that stores a credential, such as an MCP sign-in, sets it; nothing outlives the launch.
const rigMemoryKeychainEnv = "NVM_RIG_MEMORY_KEYCHAIN"

type rigKeychain struct {
	mu    sync.Mutex
	items map[string][]byte
}

func newRigKeychain() *rigKeychain {
	return &rigKeychain{items: map[string][]byte{}}
}

func (k *rigKeychain) Get(service, account string) ([]byte, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	value, ok := k.items[service+"\x00"+account]
	if !ok {
		return nil, platform.ErrNotFound
	}
	return append([]byte(nil), value...), nil
}

func (k *rigKeychain) Set(service, account string, value []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.items[service+"\x00"+account] = append([]byte(nil), value...)
	return nil
}

func (k *rigKeychain) Delete(service, account string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.items, service+"\x00"+account)
	return nil
}
