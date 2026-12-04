package app

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/platform/real"
)

// TestDeclarativeTrashRefusesTheMCPConfigAndItsFolders: the Trash action an extension declares goes through the same
// host-owned path refusal as the file service, for mcp.json and the folders that hold it.
func TestDeclarativeTrashRefusesTheMCPConfigAndItsFolders(t *testing.T) {
	shared, data := t.TempDir(), t.TempDir()
	previousShared, previousData := sharedDir, dataDir
	sharedDir, dataDir = func() string { return shared }, func() string { return data }
	t.Cleanup(func() { sharedDir, dataDir = previousShared, previousData })
	shell := fake.NewShell()
	p := &App{ports: platform.Ports{FS: real.NewPorts().FS, Shell: shell}, goos: "linux"}
	for _, path := range []string{filepath.Join(shared, "mcp.json"), shared, toolServerStoreDir(), filepath.Dir(shared)} {
		if err := p.trashUnlessHostOwned(path); !errors.Is(err, api.ErrPermission) {
			t.Fatalf("trash %s = %v; want the host-owned path refused", path, err)
		}
	}
	other := filepath.Join(shared, "notes.txt")
	if err := p.trashUnlessHostOwned(other); err != nil {
		t.Fatal(err)
	}
}
