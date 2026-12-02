package real

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// A Windows identity is the volume serial and the full 64-bit file index, not the size and time a replacing save keeps.
func TestWindowsIdentityIsTheVolumeSerialAndFileIndex(t *testing.T) {
	device, id := volumeSerialAndFileIndex(0xA1B2C3D4, 0x1, 0x2)
	if device != "2712847316" || id != "4294967298" {
		t.Fatalf("identity = %s, %s", device, id)
	}
	if _, other := volumeSerialAndFileIndex(0xA1B2C3D4, 0x2, 0x1); other == id {
		t.Fatal("two file indexes read the same")
	}
}

// A file replaced under its name with the same size and time is a different identity on the real disk.
func TestAFileReplacedUnderItsNameHasAnotherIdentity(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(path, []byte("same"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := platform.ReadFileIdentity(osFS{}, path)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := os.Lstat(path)
	staged := filepath.Join(dir, "staged")
	if err := os.WriteFile(staged, []byte("same"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(staged, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(staged, path); err != nil {
		t.Fatal(err)
	}
	after, err := platform.ReadFileIdentity(osFS{}, path)
	if err != nil {
		t.Fatal(err)
	}
	if before == after || before.Device != after.Device {
		t.Fatalf("identities %+v and %+v", before, after)
	}
}

// The no-replace rename keeps a taken destination, or refuses where the system cannot make it atomic.
func TestRenameNoReplaceNeverReplaces(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for name, text := range map[string]string{from: "a", to: "b"} {
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	err := osFS{}.RenameNoReplace(from, to)
	if errors.Is(err, platform.ErrNoReplaceUnsupported) {
		t.Skipf("no atomic no-replace rename on %s here", runtime.GOOS)
	}
	if !errors.Is(err, fs.ErrExist) {
		t.Fatalf("err = %v, want fs.ErrExist", err)
	}
	if data, _ := os.ReadFile(to); string(data) != "b" {
		t.Fatalf("destination = %q", data)
	}
	if err := (osFS{}).RenameNoReplace(from, filepath.Join(dir, "c")); err != nil {
		t.Fatal(err)
	}
}
