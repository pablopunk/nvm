package app

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/safego"
	"github.com/pablopunk/nvm/native/internal/shortcuts"
)

// lookForUserPaletteBind finds out, off the UI thread, whether the user's own desktop config already binds a key to the
// palette, and clears or restores the "No shortcut set" banner to match. It looks only while Nevermind has no palette
// shortcut of its own, and again each time the palette shows, since the user edits that config outside the app.
func (p *App) lookForUserPaletteBind() {
	integration := p.desktopSession()
	if !integration.Active() || p.shortcutsManager().PaletteAccelerator() != "" {
		return
	}
	safego.Go("desktop.user-bind", func(ctx context.Context) {
		bound := integration.UserBindRunsAction(ctx, shortcuts.PaletteToggleID)
		p.onUI(func() {
			if p.userBindsPalette == bound {
				return
			}
			p.userBindsPalette = bound
			p.showSummonNotice(p.shortcutsManager().PaletteStatus())
		})
	})
}
