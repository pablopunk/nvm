package manager

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/enablement"
	"github.com/pablopunk/nvm/native/internal/platform/real"
	"github.com/pablopunk/nvm/native/internal/portable"
	"github.com/pablopunk/nvm/native/internal/store"
)

// TestSyncedConfigChangeStartsAndStopsExtensionsWithoutRestart: a choice another machine synced into config.json is
// applied by ReconcileEnablement while the manager runs, and a choice withdrawn there stops the extension.
func TestSyncedConfigChangeStartsAndStopsExtensionsWithoutRestart(t *testing.T) {
	dir := t.TempDir()
	ports := real.NewPorts()
	config := portable.Open(ports.FS, filepath.Join(dir, "config", "config.json"))
	open := func(data string) *enablement.Set {
		s, err := store.Open(ports.FS, ports.Clock, filepath.Join(dir, data))
		if err != nil {
			t.Fatalf("store.Open: %v", err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return enablement.OpenSynced(s, config)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(Ports{Files: ports.FS, Clock: ports.Clock, Worker: real.NewWorker(), Processes: ports.Processes},
		filepath.Join(dir, "extensions"), open("linux-data"), Options{Executable: exe, DataRoot: filepath.Join(dir, "extension-data")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	h := &harness{t: t, m: m}
	if err := m.Install("acme.settings", fixtureContents(t, "acme.settings"), false); err != nil {
		t.Fatal(err)
	}
	if m.ReconcileEnablement() || m.List()[0].Enabled {
		t.Fatal("a new extension was enabled")
	}
	mac := open("mac-data")
	manifest, _, err := m.Definition("acme.settings")
	if err != nil {
		t.Fatal(err)
	}
	capabilities := reviewedCapabilities(manifest)
	if err := mac.SetEnabled("acme.settings", true, capabilities); err != nil {
		t.Fatal(err)
	}
	if !m.ReconcileEnablement() {
		t.Fatal("the synced enable was not applied")
	}
	h.waitRunning("acme.settings")
	if err := mac.SetEnabled("acme.settings", false, nil); err != nil {
		t.Fatal(err)
	}
	if !m.ReconcileEnablement() || m.List()[0].Enabled {
		t.Fatal("the synced disable was not applied")
	}
}

// TestAnInvalidManifestIsNotMigratedIntoTheSyncedConfig: reading the enabled state of an invalid manifest does not move
// its local choice into config.json pinned to the names it declares.
func TestAnInvalidManifestIsNotMigratedIntoTheSyncedConfig(t *testing.T) {
	dir := t.TempDir()
	ports := real.NewPorts()
	local, err := store.Open(ports.FS, ports.Clock, filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	localSet := enablement.Open(local)
	for _, id := range []string{"acme.theme", "nevermind.theme"} {
		if err := localSet.SetEnabled(id, true, nil); err != nil {
			t.Fatal(err)
		}
	}
	_ = local.Close()
	upgraded, err := store.Open(ports.FS, ports.Clock, filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = upgraded.Close() })
	config := portable.Open(ports.FS, filepath.Join(dir, "config", "config.json"))
	m := &Manager{enabled: enablement.OpenSynced(upgraded, config)}
	invalid := api.Manifest{APIVersion: "1.0", Identity: api.Identity{ID: "acme.theme", Title: "Acme Theme"}, Capabilities: []api.Capability{"foo,system"}}
	if m.isEnabled(invalid) {
		t.Fatal("an invalid manifest reads as enabled")
	}
	doc, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, pinned := doc.Value("extensions", "enabled", "acme.theme"); pinned {
		t.Fatal("the invalid manifest's names were pinned into config.json")
	}
	valid := invalid
	valid.Capabilities = []api.Capability{"system"}
	if !m.isEnabled(valid) {
		t.Fatal("the fixed manifest lost its local choice")
	}
	reserved := valid
	reserved.ID = "nevermind.theme"
	if m.isEnabled(reserved) {
		t.Fatal("a folder manifest that claims a reserved id reads as enabled")
	}
	if _, pinned := mustLoad(t, config).Value("extensions", "enabled", "nevermind.theme"); pinned {
		t.Fatal("a folder manifest that claims a reserved id was pinned")
	}
}

func mustLoad(t *testing.T, config *portable.Store) portable.Document {
	t.Helper()
	doc, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	return doc
}
