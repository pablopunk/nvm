package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	clipboardbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/clipboard"
	timersbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/timers"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// paletteHitTitled is the hit titled title that a palette search for query returns.
func paletteHitTitled(t *testing.T, p *App, query, title string) codemode.PaletteHit {
	t.Helper()
	for _, hit := range p.paletteHost().Search(context.Background(), query) {
		if hit.Item.Title == title {
			return hit
		}
	}
	t.Fatalf("a palette search for %q has no %q", query, title)
	return codemode.PaletteHit{}
}

// shownPaletteInTestWindow is the golden palette, shown in a test window.
func shownPaletteInTestWindow(t *testing.T) (*App, *testWindow) {
	t.Helper()
	p := goldenPalette(t)
	win := &testWindow{}
	p.Attach(win)
	p.Palette.Show()
	return p, win
}

// A search reads public metadata from the catalog: titles, kinds and extension names, never a subtitle, which can hold
// an account or a local path, and never a row only a built-in's search answers.
func TestPaletteSearchReturnsPublicMetadataOnly(t *testing.T) {
	p := goldenPalette(t)
	host := p.paletteHost()
	clipboard := paletteHitTitled(t, p, "clipboard history", clipboardCommandTitle)
	if clipboard.Item.Kind != api.PaletteExtensionCommand || clipboard.Item.Extension == "" || clipboard.Item.Ref != "" {
		t.Fatalf("clipboard history = %+v", clipboard.Item)
	}
	if updates := paletteHitTitled(t, p, "check for updates", checkForUpdatesTitle); updates.Item.Kind != api.PaletteCommand {
		t.Fatalf("check for updates = %+v", updates.Item)
	}
	if builder := paletteHitTitled(t, p, "new extension", createExtensionWithAITitle); !builder.Item.TakesPrompt {
		t.Fatalf("the builder entry = %+v; want it to take a prompt", builder.Item)
	}
	var subtitles []string
	for _, cmd := range p.commands() {
		if cmd.Subtitle != "" {
			subtitles = append(subtitles, cmd.Subtitle)
		}
	}
	subtitles = append(subtitles, "Browse and paste what you copied")
	for _, query := range []string{"", "clipboard", "settings", "nevermind", "update", "log", "lock screen"} {
		var items []api.PaletteItem
		for _, hit := range host.Search(context.Background(), query) {
			items = append(items, hit.Item)
			if hit.Item.Title == "Lock Screen" {
				t.Fatalf("a search for %q ran a built-in's search: %+v", query, hit.Item)
			}
		}
		data, _ := json.Marshal(items)
		for _, subtitle := range subtitles {
			if strings.Contains(string(data), subtitle) {
				t.Fatalf("a search for %q returned the subtitle %q: %s", query, subtitle, data)
			}
		}
	}
}

// Only an item the allowlist names is navigation only, and only when a built-in adds it; everything else is External,
// with the effect the host knows.
func TestPaletteClassesFollowTheNavigationAllowlist(t *testing.T) {
	p := goldenPalette(t)
	if clipboard := mustPaletteTarget(t, p, paletteHitTitled(t, p, "clipboard history", clipboardCommandTitle)); !clipboard.navigationOnly {
		t.Fatal("Clipboard History is not navigation only")
	}
	updates := mustPaletteTarget(t, p, paletteHitTitled(t, p, "check for updates", checkForUpdatesTitle))
	if updates.navigationOnly || updates.effect == "" {
		t.Fatalf("Check for Updates = navigation %v, effect %q; want External with its effect", updates.navigationOnly, updates.effect)
	}
	timers := manager.CommandResult{ExtensionID: timersbuiltin.ID, Title: "Timers"}
	cancel := extensionCommandTarget(timers, api.Command{ID: timersbuiltin.CancelCommandID, Title: "Cancel Timer"}, "r1", true)
	if cancel.navigationOnly || cancel.effect != "cancels the running timer" || cancel.runsExtensionCode {
		t.Fatalf("Cancel Timer = %+v; want External with its effect", cancel)
	}
	impostor := manager.CommandResult{ExtensionID: clipboardbuiltin.ID, Title: "Clipboard"}
	notBuiltIn := extensionCommandTarget(impostor, api.Command{ID: clipboardbuiltin.ListCommandID, Title: clipboardCommandTitle}, "r1", false)
	if notBuiltIn.navigationOnly || !notBuiltIn.runsExtensionCode {
		t.Fatalf("a folder extension's command = %+v; want External and its own code", notBuiltIn)
	}
}

func mustPaletteTarget(t *testing.T, p *App, hit codemode.PaletteHit) paletteTarget {
	t.Helper()
	target, err := p.unchangedPaletteTarget(hit.Target)
	if err != nil {
		t.Fatal(err)
	}
	return target
}

// An item whose operation or extension revision changed since the search is refused, at prepare and at open.
func TestPaletteOpenRefusesAChangedOperationOrRevision(t *testing.T) {
	p, _ := shownPaletteInTestWindow(t)
	host := p.paletteHost()
	ctx := context.Background()
	for _, hit := range []codemode.PaletteHit{
		paletteHitTitled(t, p, "keyboard shortcuts", "Keyboard Shortcuts"),
		paletteHitTitled(t, p, "clipboard history", clipboardCommandTitle),
	} {
		changedOperation, changedRevision := hit.Target, hit.Target
		changedOperation.Operation += "-changed"
		changedRevision.Revision += "-reinstalled"
		for _, changed := range []codemode.PaletteTarget{changedOperation, changedRevision} {
			if _, err := host.Prepare(ctx, changed); !errors.Is(err, errPaletteTargetChanged) {
				t.Fatalf("%s: prepare of a changed target = %v", hit.Item.Title, err)
			}
		}
		opening, err := host.Prepare(ctx, hit.Target)
		if err != nil {
			t.Fatal(err)
		}
		opening.Target = changedOperation
		if err := host.Open(ctx, opening, ""); !errors.Is(err, errPaletteTargetChanged) {
			t.Fatalf("%s: open of a changed target = %v", hit.Item.Title, err)
		}
	}
}

// An open the user allowed runs on the page they allowed it from: a palette they dismissed is not shown again, and a
// page they left refuses it. On that page, the item opens above it, as selecting its row does.
func TestPaletteOpenRunsOnlyOnTheApprovedPage(t *testing.T) {
	p, win := shownPaletteInTestWindow(t)
	host := p.paletteHost()
	ctx := context.Background()
	hit := paletteHitTitled(t, p, "keyboard shortcuts", "Keyboard Shortcuts")

	dismissed, err := host.Prepare(ctx, hit.Target)
	if err != nil {
		t.Fatal(err)
	}
	p.Palette.Hide()
	if err := host.Open(ctx, dismissed, ""); !errors.Is(err, errPalettePageLeft) || win.visible {
		t.Fatalf("open after a dismissal = %v, shown again %v", err, win.visible)
	}
	if _, err := host.Prepare(ctx, hit.Target); !errors.Is(err, errPaletteHidden) {
		t.Fatalf("prepare while hidden = %v", err)
	}

	p.Palette.Show()
	left, err := host.Prepare(ctx, hit.Target)
	if err != nil {
		t.Fatal(err)
	}
	p.Palette.Push(&palette.View{Title: "Elsewhere", Search: func(string) []search.Item { return nil }})
	if err := host.Open(ctx, left, ""); !errors.Is(err, errPalettePageLeft) {
		t.Fatalf("open after leaving the page = %v", err)
	}

	approved, err := host.Prepare(ctx, hit.Target)
	if err != nil {
		t.Fatal(err)
	}
	below := p.Palette.Top()
	if err := host.Open(ctx, approved, ""); err != nil {
		t.Fatal(err)
	}
	if top := p.Palette.Top(); top == below || top.Title != "Keyboard Shortcuts" {
		t.Fatalf("the palette shows %q; want Keyboard Shortcuts above the approved page", top.Title)
	}
}

// A menu bar show or hide toggle is not in the catalog: which way it goes is decided when it runs, and showing an item
// runs the extension's menu bar renderer.
func TestPaletteCatalogLeavesOutMenuBarToggles(t *testing.T) {
	p := goldenPalette(t)
	var toggles []string
	for _, cmd := range p.commands() {
		if isMenuBarToggle(cmd) {
			toggles = append(toggles, cmd.Title)
		}
	}
	if len(toggles) == 0 {
		t.Fatal("the golden palette has no menu bar toggle to leave out")
	}
	for _, title := range toggles {
		for _, hit := range p.paletteHost().Search(context.Background(), title) {
			if strings.HasPrefix(hit.Target.Identity, "nevermind:"+menuBarToggleIDPrefix) || hit.Item.Title == title {
				t.Fatalf("a search for %q found the menu bar toggle %+v", title, hit)
			}
		}
	}
	for _, hit := range p.paletteHost().Search(context.Background(), "menu bar") {
		if strings.HasPrefix(hit.Target.Identity, "nevermind:"+menuBarToggleIDPrefix) {
			t.Fatalf("a search for menu bar found %+v", hit)
		}
	}
}

// Leaving the approved page and coming back to it is a new presentation of that page: the open allowed before is refused.
func TestPaletteOpenIsRefusedAfterLeavingAndReturningToThePage(t *testing.T) {
	p, _ := shownPaletteInTestWindow(t)
	host := p.paletteHost()
	ctx := context.Background()
	approved, err := host.Prepare(ctx, paletteHitTitled(t, p, "keyboard shortcuts", "Keyboard Shortcuts").Target)
	if err != nil {
		t.Fatal(err)
	}
	below := p.Palette.Top()
	p.Palette.Push(&palette.View{Title: "Elsewhere", Search: func(string) []search.Item { return nil }})
	p.Palette.PopPage()
	if p.Palette.Top() != below {
		t.Fatal("popping did not return to the approved page")
	}
	if err := host.Open(ctx, approved, ""); !errors.Is(err, errPalettePageLeft) {
		t.Fatalf("open after leaving and returning to the page = %v", err)
	}
}
