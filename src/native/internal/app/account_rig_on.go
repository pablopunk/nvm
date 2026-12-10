//go:build automation

package app

import (
	"encoding/json"
	"log"
	"os"
	"strings"
	"sync"

	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/backend/auth"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// rigBackendEnv names the origin of the rig's fake backend. The rig sets it on every launch (internal/rigtest).
const rigBackendEnv = "NVM_RIG_BACKEND"

// rigUnreachableOrigin is the origin an automation launch uses when no fake backend was named. The discard port
// refuses every connection, so a rig launch never reaches the production backend.
const rigUnreachableOrigin = "http://127.0.0.1:9"

// applyRigBackend points the account at the rig's fake backend and pins it there, so Settings and deep links cannot
// move it to production. The origin must be a loopback HTTP origin, or the
// app stops rather than fall back to production. Sign-in opens no browser, since the rig approves the code through
// the fake, and tokens stay in memory, so no test writes to the keyring of the machine it runs on.
func applyRigBackend(deps *auth.Deps) {
	origin := strings.TrimSpace(os.Getenv(rigBackendEnv))
	if origin == "" {
		origin = rigUnreachableOrigin
	}
	environment, err := backend.NewEnvironment(backend.EnvironmentDevelopment, origin, false)
	if err != nil {
		log.Fatalf("rig: %s must name a loopback http origin: %v", rigBackendEnv, err)
	}
	deps.Origin = &environment
	deps.Pinned = true
	deps.Packaged = false
	deps.Browser = nil
	deps.Keychain = accountRigKeychain()
}

// rigKeychainFileEnv names a file that keeps the rig's keychain across launches, so a live journey signs in once.
const rigKeychainFileEnv = "NVM_RIG_KEYCHAIN_FILE"

// accountRigKeychain is the in-memory keychain, or a file-backed one when NVM_RIG_KEYCHAIN_FILE names a file.
func accountRigKeychain() platform.Keychain {
	if path := strings.TrimSpace(os.Getenv(rigKeychainFileEnv)); path != "" {
		return &fileKeychain{path: path}
	}
	return fake.NewKeychain()
}

// fileKeychain keeps secrets in one JSON file. It exists only in automation builds, for live rig journeys.
type fileKeychain struct {
	mu   sync.Mutex
	path string
}

func (k *fileKeychain) load() map[string][]byte {
	secrets := map[string][]byte{}
	if data, err := os.ReadFile(k.path); err == nil {
		_ = json.Unmarshal(data, &secrets)
	}
	return secrets
}

func (k *fileKeychain) Get(service, account string) ([]byte, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if value, ok := k.load()[service+"\x00"+account]; ok {
		return value, nil
	}
	return nil, platform.ErrNotFound
}

func (k *fileKeychain) Set(service, account string, value []byte) error {
	return k.change(func(secrets map[string][]byte) { secrets[service+"\x00"+account] = value })
}

func (k *fileKeychain) Delete(service, account string) error {
	return k.change(func(secrets map[string][]byte) { delete(secrets, service+"\x00"+account) })
}

func (k *fileKeychain) change(apply func(map[string][]byte)) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	secrets := k.load()
	apply(secrets)
	data, err := json.Marshal(secrets)
	if err != nil {
		return err
	}
	return os.WriteFile(k.path, data, 0o600)
}
