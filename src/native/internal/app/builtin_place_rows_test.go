package app

import (
	"path/filepath"
	"slices"
	"testing"

	placesbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/places"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/shortcuts"
	"github.com/pablopunk/nvm/native/internal/shortcuts/actioncli"
)

func TestPlaceAliasAndTitleFindTheSameRowOnce(t *testing.T) {
	p := goldenPalette(t)
	mustSetShortcut(t, p.shortcutsManager(), shortcuts.CommandPlaceDownloads, "Command+Alt+D")
	for _, alias := range []string{"zq landing", "downloads"} {
		if err := p.aliasStore().Add(shortcuts.CommandPlaceDownloads, alias); err != nil {
			t.Fatal(err)
		}
	}
	for _, query := range []string{"zq landing", "downloads"} {
		goldenQuery(p, query)
		matches := 0
		for _, row := range p.Results() {
			if row.Source != placesbuiltin.ID || row.ID != placesbuiltin.DownloadsID {
				continue
			}
			matches++
			want := []string{"Open Downloads", setShortcutTitle, removeShortcutTitle, setAliasTitle}
			if !slices.Equal(searchActionTitles(row.Actions), want) || row.Accessory != p.shortcutLabelOf("Command+Alt+D") {
				t.Errorf("query %q returned row with actions %v and accessory %q", query, searchActionTitles(row.Actions), row.Accessory)
			}
		}
		if matches != 1 {
			t.Errorf("query %q found %d Downloads rows, want 1", query, matches)
		}
	}
}

func TestPlaceActionsResolveForShortcutAndCLI(t *testing.T) {
	p := goldenPalette(t)
	p.Attach(&testWindow{})
	shell := fake.NewShell()
	p.ports.Shell = shell
	if title, ok := p.resolveShortcutTitle(shortcuts.CommandPlaceDownloads); !ok || title != "Downloads" {
		t.Fatalf("shortcut target = %q, found = %v", title, ok)
	}
	if !p.actionRunnable(shortcuts.CommandPlaceDownloads) {
		t.Fatal("Downloads action is unavailable for binding")
	}
	p.runShortcutCommand(shortcuts.CommandPlaceDocuments)
	if response := p.runActionCommandOnUI(shortcuts.CommandPlaceDownloads, nil); response.Outcome != actioncli.Opened {
		t.Fatalf("CLI response = %+v", response)
	}
	home := goldenHome(t)
	want := []fake.ShellCall{
		{Op: fake.OpShellOpenPath, Arg: filepath.Join(home, "Documents")},
		{Op: fake.OpShellOpenPath, Arg: filepath.Join(home, "Downloads")},
	}
	if calls := shell.Calls(); !slices.Equal(calls, want) || p.Visible() {
		t.Fatalf("shell calls = %+v, want %+v, palette visible = %v", calls, want, p.Visible())
	}

	p.systemSvc = newSystemServices(fake.NewSet().Ports(), p.goos)
	if p.actionRunnable(shortcuts.CommandPlaceDownloads) {
		t.Fatal("a place with no home can be bound")
	}
	if response := p.runActionCommandOnUI(shortcuts.CommandPlaceDownloads, nil); response.Outcome != actioncli.Rejected {
		t.Fatalf("CLI response for an unavailable place = %+v", response)
	}
	if calls := shell.Calls(); !slices.Equal(calls, want) {
		t.Fatalf("unavailable place produced shell calls: %+v", calls)
	}
}
