package shortcuts

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/portable"
	"github.com/pablopunk/nvm/native/internal/store"
)

const sharedConfigPath = "/home/owner/.config/nevermind/config.json"

type machinePaletteFixture struct {
	shared *portable.Store
	local  *store.Collection[MachinePaletteDocument]
	doc    Persistence
}

func newMachinePaletteFixture(t *testing.T, config string) machinePaletteFixture {
	t.Helper()
	files := fake.NewFS()
	if err := files.MkdirAll("/home/owner/.config/nevermind", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := files.WriteFile(sharedConfigPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(files, fake.NewClock(), "/home/owner/.local/share/nevermind")
	if err != nil {
		t.Fatal(err)
	}
	shared := portable.Open(files, sharedConfigPath)
	local := OpenMachinePalette(st)
	return machinePaletteFixture{shared: shared, local: local, doc: WithMachinePalette(NewPortableDocument(shared), local)}
}

func (f machinePaletteFixture) sharedPalette(t *testing.T) string {
	t.Helper()
	stored, err := f.shared.Load()
	if err != nil {
		t.Fatal(err)
	}
	palette, _ := stored.String("settings", "paletteHotkey")
	return palette
}

func (f machinePaletteFixture) localPalette(t *testing.T) string {
	t.Helper()
	stored, err := f.local.Load()
	if err != nil {
		t.Fatal(err)
	}
	if stored.Palette == nil {
		return "<unset>"
	}
	return *stored.Palette
}

func TestMachineAdoptsTheSyncedPaletteHotkeyOnce(t *testing.T) {
	f := newMachinePaletteFixture(t, oneXShortcuts)
	doc, err := f.doc.Load()
	if err != nil {
		t.Fatal(err)
	}
	if doc.Palette != "Command+Space" {
		t.Fatalf("palette = %q; want the synced one before the machine chose its own", doc.Palette)
	}
	if got := f.localPalette(t); got != "Command+Space" {
		t.Fatalf("local palette = %q; the machine did not adopt the synced one", got)
	}
}

func TestPaletteHotkeyChangeStaysOnThisMachine(t *testing.T) {
	f := newMachinePaletteFixture(t, oneXShortcuts)
	if err := f.doc.Update(func(d *Document) {
		d.Palette = "Alt+Space"
		d.Actions["extension-action:window-management:layout.center"] = "Command+Alt+C"
	}); err != nil {
		t.Fatal(err)
	}
	if got := f.sharedPalette(t); got != "Command+Space" {
		t.Errorf("config.json palette = %q; the palette hotkey was synced", got)
	}
	if got := f.localPalette(t); got != "Alt+Space" {
		t.Errorf("local palette = %q", got)
	}
	doc, err := f.doc.Load()
	if err != nil {
		t.Fatal(err)
	}
	if doc.Palette != "Alt+Space" {
		t.Errorf("palette = %q", doc.Palette)
	}
	if got := doc.Actions["extension-action:window-management:layout.center"]; got != "Command+Alt+C" {
		t.Errorf("an action shortcut did not reach config.json: %q", got)
	}
}

func TestSyncedPaletteHotkeyDoesNotOverrideThisMachine(t *testing.T) {
	f := newMachinePaletteFixture(t, oneXShortcuts)
	if err := f.doc.Update(func(d *Document) { d.Palette = "Alt+Space" }); err != nil {
		t.Fatal(err)
	}
	if err := f.shared.Update(func(stored portable.Document) {
		stored.SetValue("Control+Space", "settings", "paletteHotkey")
	}); err != nil {
		t.Fatal(err)
	}
	doc, err := f.doc.Load()
	if err != nil {
		t.Fatal(err)
	}
	if doc.Palette != "Alt+Space" {
		t.Errorf("palette = %q; a synced config.json changed this machine's palette hotkey", doc.Palette)
	}
}

func TestMachineWithoutAPaletteHotkeyKeepsNone(t *testing.T) {
	f := newMachinePaletteFixture(t, "{\n  \"version\": 1,\n  \"settings\": {}\n}\n")
	doc, err := f.doc.Load()
	if err != nil {
		t.Fatal(err)
	}
	if doc.Palette != "" {
		t.Errorf("palette = %q", doc.Palette)
	}
	if got := f.localPalette(t); got != "<unset>" {
		t.Errorf("local palette = %q; a blank palette hotkey was adopted", got)
	}
}
