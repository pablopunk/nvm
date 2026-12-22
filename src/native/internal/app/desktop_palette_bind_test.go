package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/shortcuts"
)

// TestUsersOwnPaletteBindClearsTheUnsetShortcutBanner binds a palette key in the user's own Hyprland config: the "No
// shortcut set" banner goes away, and comes back once that bind is removed.
func TestUsersOwnPaletteBindClearsTheUnsetShortcutBanner(t *testing.T) {
	session, integration := newHyprlandSession(t, false)
	p := goldenPalette(t)
	queue := make(completionUIQueue, 256)
	p.uiQueue = queue
	p.desktop = integration
	p.shortcutMgr = shortcuts.NewManager(shortcuts.Setup{
		Doc: shortcuts.NewMemoryDocument(shortcuts.DefaultDocument("")), Hotkeys: p.ports.Hotkeys, Clock: p.ports.Clock, GOOS: "linux",
	})
	tt := ui.NewTester(p.View, width, height)
	showsBanner := func() bool {
		tt.Frame()
		return tt.HasText("No shortcut set")
	}
	p.showSummonNotice(p.shortcutMgr.Start())
	if !showsBanner() {
		t.Fatalf("no banner without any shortcut; texts %q", tt.Texts())
	}

	session.binds.Store(`[{"modmask":8,"key":"space","dispatcher":"exec","arg":"nevermind run palette-toggle"}]`)
	p.lookForUserPaletteBind()
	runUICallbacksUntil(t, queue, func() bool { return p.userBindsPalette })
	if showsBanner() {
		t.Fatal("the banner stayed although the user's own bind opens the palette")
	}

	session.binds.Store("[]")
	p.lookForUserPaletteBind()
	runUICallbacksUntil(t, queue, func() bool { return !p.userBindsPalette })
	if !showsBanner() {
		t.Fatal("the banner did not come back after the bind was removed")
	}
}
