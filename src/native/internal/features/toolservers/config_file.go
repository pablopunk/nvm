package toolservers

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"sync"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// ConfigFileName is the name of the server list in the shared folder, next to extensions/.
const ConfigFileName = "mcp.json"

const (
	configFileMode   fs.FileMode = 0o600
	configFolderMode fs.FileMode = 0o755
	// MaxConfigBytes bounds mcp.json and every imported source file.
	MaxConfigBytes = 1 << 20
)

// Errors of the config file.
var (
	ErrConfigConflict     = errors.New("mcp.json changed while saving")
	ErrConfigDanglingLink = errors.New("mcp.json is a symbolic link to a missing file")
	ErrConfigNotRegular   = errors.New("not a regular file")
	ErrConfigTooLarge     = errors.New("larger than 1 MiB")
)

// readBoundedRegularFile reads a regular file of at most MaxConfigBytes through one handle opened without following
// a final link and without blocking, so a folder, device or pipe is refused on the handle itself, before any read,
// and a larger file is refused without being loaded. It returns the content and the identity of what it read.
func readBoundedRegularFile(files platform.FS, name string) ([]byte, string, error) {
	sources, ok := files.(platform.FileSources)
	if !ok {
		return nil, "", fmt.Errorf("%s: %w: this file system cannot open files safely", name, ErrConfigNotRegular)
	}
	source, err := sources.OpenReadNoFollow(name)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		return nil, "", err
	}
	if err != nil {
		return nil, "", fmt.Errorf("%s: %w: %v", name, ErrConfigNotRegular, err)
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return nil, "", err
	}
	if !info.Mode().IsRegular() {
		return nil, "", fmt.Errorf("%s: %w", name, ErrConfigNotRegular)
	}
	data, err := io.ReadAll(io.LimitReader(source, MaxConfigBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > MaxConfigBytes {
		return nil, "", fmt.Errorf("%s: %w", name, ErrConfigTooLarge)
	}
	return data, source.Identity(), nil
}

// ConfigFile reads and writes mcp.json at one path. Every Update rereads the file, notes the identity of the file the
// path resolves to and the hash of its content, applies the change to that copy, stages the result next to it, and,
// right before the rename, checks that the path still resolves to the same file with the same identity and content.
// Anything else is ErrConfigConflict and nothing is written. An editor that writes between that last check and the
// rename is the one remaining race; the watcher then reloads what it wrote.
type ConfigFile struct {
	files platform.FS
	path  string
	mu    sync.Mutex
	// beforeCommit runs after the new file is staged and before the final check. Tests use it to change the file.
	beforeCommit func()
}

// OpenConfigFile returns the config file at path.
func OpenConfigFile(files platform.FS, path string) *ConfigFile {
	return &ConfigFile{files: files, path: path}
}

// configSnapshot is what a write checks did not change: the resolved file, its identity and its content hash.
type configSnapshot struct {
	target   string
	exists   bool
	identity string
	hash     string
}

// Read returns the servers on disk. A missing file has none.
func (f *ConfigFile) Read() (Config, error) {
	_, data, err := f.snapshot()
	if err != nil {
		return Config{}, err
	}
	return ParseConfig(data)
}

// serverEntries returns the raw server entries on disk.
func (f *ConfigFile) serverEntries() (map[string]json.RawMessage, error) {
	_, data, err := f.snapshot()
	if err != nil {
		return nil, err
	}
	doc, err := decodeConfigDocument(data)
	if err != nil {
		return nil, err
	}
	return doc.servers(), nil
}

// Update applies change to the servers on disk and writes the result with mode 0600. It never writes over an
// invalid file, and it reports ErrConfigConflict when the file changed or the link was retargeted while saving.
func (f *ConfigFile) Update(change func(*ConfigEditor) error) error {
	_, err := f.UpdateCommitted(change)
	return err
}

// UpdateCommitted is Update that also returns the server entries exactly as committed, so the host records its own
// write from what it wrote rather than from a later read that may already hold someone else's edit.
func (f *ConfigFile) UpdateCommitted(change func(*ConfigEditor) error) (map[string]json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	before, data, err := f.snapshot()
	if err != nil {
		return nil, err
	}
	encoded, err := applyConfigChange(data, change)
	if err != nil {
		return nil, err
	}
	if !before.exists || !bytes.Equal(encoded, data) {
		if err := f.commit(before, encoded); err != nil {
			return nil, err
		}
	}
	doc, err := decodeConfigDocument(encoded)
	if err != nil {
		return nil, err
	}
	return doc.servers(), nil
}

// checkFits reports, without writing, whether change applied to the file on disk gives a document Read accepts.
func (f *ConfigFile) checkFits(change func(*ConfigEditor) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, data, err := f.snapshot()
	if err != nil {
		return err
	}
	_, err = applyConfigChange(data, change)
	return err
}

// applyConfigChange is the document change applied to data, refused when it is invalid or larger than Read accepts.
func applyConfigChange(data []byte, change func(*ConfigEditor) error) ([]byte, error) {
	doc, err := decodeConfigDocument(data)
	if err != nil {
		return nil, err
	}
	if err := change(&ConfigEditor{doc: doc}); err != nil {
		return nil, err
	}
	encoded, err := doc.encode()
	if err != nil {
		return nil, err
	}
	if len(encoded) > MaxConfigBytes {
		return nil, ErrConfigTooLarge
	}
	if _, err := ParseConfig(encoded); err != nil {
		return nil, err
	}
	return encoded, nil
}

func (f *ConfigFile) commit(before configSnapshot, encoded []byte) error {
	dir := filepath.Dir(before.target)
	if err := f.files.MkdirAll(dir, configFolderMode); err != nil {
		return fmt.Errorf("mcp.json folder could not be created: %w", err)
	}
	staged := filepath.Join(dir, "."+filepath.Base(before.target)+"."+randomSuffix()+".tmp")
	if err := f.stage(staged, encoded); err != nil {
		_ = f.files.Remove(staged)
		return err
	}
	if f.beforeCommit != nil {
		f.beforeCommit()
	}
	if after, _, err := f.snapshot(); err != nil || !after.same(before) {
		_ = f.files.Remove(staged)
		return ErrConfigConflict
	}
	if err := f.files.Rename(staged, before.target); err != nil {
		_ = f.files.Remove(staged)
		return fmt.Errorf("mcp.json could not be replaced: %w", err)
	}
	_ = f.files.Sync(dir)
	return nil
}

// stage claims a fresh name next to the target and writes the new content there, never into a file someone placed
// at that name first.
func (f *ConfigFile) stage(name string, data []byte) error {
	if err := f.files.CreateExclusive(name, data, configFileMode); err != nil {
		return fmt.Errorf("mcp.json could not be written: %w", err)
	}
	if err := f.files.Chmod(name, configFileMode); err != nil {
		return fmt.Errorf("mcp.json mode could not be set: %w", err)
	}
	if err := f.files.Sync(name); err != nil {
		return fmt.Errorf("mcp.json could not be synced: %w", err)
	}
	return nil
}

func (f *ConfigFile) snapshot() (configSnapshot, []byte, error) {
	target, err := f.files.EvalSymlinks(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		if f.isLink() {
			return configSnapshot{}, nil, ErrConfigDanglingLink
		}
		return configSnapshot{target: f.path}, nil, nil
	}
	if err != nil {
		return configSnapshot{}, nil, err
	}
	data, identity, err := readBoundedRegularFile(f.files, target)
	if err != nil {
		return configSnapshot{}, nil, fmt.Errorf("mcp.json could not be read: %w", err)
	}
	sum := sha256.Sum256(data)
	return configSnapshot{target: target, exists: true, identity: identity, hash: hex.EncodeToString(sum[:])}, data, nil
}

func (f *ConfigFile) isLink() bool {
	info, err := f.files.Lstat(f.path)
	return err == nil && info.Mode()&fs.ModeSymlink != 0
}

func (s configSnapshot) same(other configSnapshot) bool {
	return s.target == other.target && s.exists == other.exists && s.identity == other.identity && s.hash == other.hash
}

func randomSuffix() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
