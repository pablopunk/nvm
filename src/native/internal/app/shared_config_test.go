package app

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/portable"
	"github.com/pablopunk/nvm/native/internal/search"
	"github.com/pablopunk/nvm/native/internal/shortcuts"
	"github.com/pablopunk/nvm/native/internal/update"
)

type countingConfigReads struct {
	*fake.FS
	reads atomic.Int32
}

func (f *countingConfigReads) ReadFile(path string) ([]byte, error) {
	f.reads.Add(1)
	return f.FS.ReadFile(path)
}

func TestRootSearchKeepsConfigReadsOffTheInputPath(t *testing.T) {
	p, files := sharedConfigApp(t)
	if err := files.WriteFile(sharedFixtureConfig, []byte(oneXSharedConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	counted := &countingConfigReads{FS: files}
	p.sharedConfig = portable.Open(counted, sharedFixtureConfig)
	const accelerator = "Command+Shift+S"
	if err := p.sharedConfig.Update(func(doc portable.Document) {
		doc.SetValue(accelerator, "shortcuts", shortcuts.PortableKeyOf(shortcuts.CommandSettings))
	}); err != nil {
		t.Fatal(err)
	}
	p.aliasList = nil
	p.shortcutsManager()
	counted.reads.Store(0)

	var commands search.Provider
	for range "find the notes I was editing this morning" {
		for _, provider := range p.rootProviders() {
			if provider.ID() == "commands" {
				commands = provider
			}
		}
	}
	if got := counted.reads.Load(); got != 0 {
		t.Fatalf("preparing root providers read config.json %d times", got)
	}
	if commands == nil {
		t.Fatal("no command provider")
	}
	row := findRowTitled(t, commands.Root(context.Background()), "Settings")
	if want := p.shortcutLabelOf(accelerator); row.Accessory != want {
		t.Fatalf("settings shortcut = %q, want %q", row.Accessory, want)
	}
	reads := counted.reads.Load()
	if reads == 0 {
		t.Fatal("command provider did not load the saved bindings")
	}
	commands.Root(context.Background())
	if got := counted.reads.Load(); got != reads {
		t.Fatalf("same query reread config.json (%d reads, previously %d)", got, reads)
	}
}

const sharedFixtureConfig = "/nvm-fixture/shared/nevermind/config.json"

// sharedConfigApp is a golden palette whose config store sits on a fake disk the test can read back.
func sharedConfigApp(t *testing.T) (*App, *fake.FS) {
	t.Helper()
	p := goldenPalette(t)
	files := fake.NewFS()
	if err := files.MkdirAll("/nvm-fixture/shared/nevermind", 0o755); err != nil {
		t.Fatal(err)
	}
	p.sharedConfig = portable.Open(files, sharedFixtureConfig)
	p.shortcutMgr = nil
	p.hyper = nil
	return p, files
}

func TestDiagnosticsSwitchIsSavedInConfigJSONForOneX(t *testing.T) {
	p, files := sharedConfigApp(t)
	p.toggleDiagnostics()
	data, err := files.ReadFile(sharedFixtureConfig)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"errorReporting": false`) {
		t.Fatalf("config.json does not hold the withdrawal:\n%s", data)
	}
	if !p.diagnosticsOff() {
		t.Fatal("the switch did not read back as off")
	}
}

func TestUpdateChannelIsSavedInConfigJSON(t *testing.T) {
	p, files := sharedConfigApp(t)
	channels := newUpdateChannels(p)
	if err := channels.SetChannel(update.ChannelNightly); err != nil {
		t.Fatal(err)
	}
	data, err := files.ReadFile(sharedFixtureConfig)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"updateChannel": "nightly"`) {
		t.Fatalf("config.json does not hold the channel:\n%s", data)
	}
	if channels.Channel() != update.ChannelNightly {
		t.Fatal("the channel did not read back as nightly")
	}
}

// oneXSharedConfig is a config.json 1.x wrote: the palette, and shortcuts for apps, dictation, emoji and window layouts.
const oneXSharedConfig = `{
  "version": 1,
  "settings": {
    "paletteHotkey": "Command+Space",
    "hyperKey": "Command+Control+Alt",
    "errorReporting": true,
    "updateChannel": "dev",
    "menuBarIconStyle": "bolt-outline"
  },
  "shortcuts": {
    "extension-root:nevermind.apps:app:/Applications/Slack.app": "Command+Control+Alt+D",
    "extension-root:nevermind.dictation:dictation": "Command+Control+Alt+V",
    "extension:nevermind.emoji-symbols:emoji-symbols": "Command+Shift+E"
  },
  "ai": {
    "defaultModel": "smart"
  }
}
`

func TestOneXShortcutsAppearAsBoundRowsInTwoOh(t *testing.T) {
	p, files := sharedConfigApp(t)
	if err := files.WriteFile(sharedFixtureConfig, []byte(oneXSharedConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	accelerators := map[string]string{}
	for _, entry := range p.shortcutsManager().Entries() {
		accelerators[entry.ActionID] = entry.Accelerator
	}
	if got := p.shortcutsManager().PaletteAccelerator(); got != "Command+Space" {
		t.Fatalf("palette = %q; want Command+Space", got)
	}
	want := map[string]string{
		"app:/Applications/Slack.app": "Command+Control+Alt+D",
		"command:dictate":             "Command+Control+Alt+V",
		"command:emoji-symbols":       "Command+Shift+E",
	}
	for actionID, accelerator := range want {
		if got := accelerators[actionID]; got != accelerator {
			t.Errorf("%s = %q; want %q", actionID, got, accelerator)
		}
	}
}
