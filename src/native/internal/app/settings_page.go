package app

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/ext/builtins/settings"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/safego"
	"github.com/pablopunk/nvm/native/internal/search"
)

// settingsPage is the settings page the root's Settings command and the menu bar open. The Settings built-in declares
// its rows, and the palette draws them.
func (p *App) settingsPage() *palette.View {
	p.refreshLaunchAtLogin()
	return p.builtInOpenPage(settings.ID, unavailableSettingsPage())
}

// refreshLaunchAtLogin reads the sign-in start off the UI thread. The page draws the last known state meanwhile, and is
// drawn again only when the user changed it outside the app.
func (p *App) refreshLaunchAtLogin() {
	login := p.launchAtLogin
	if !login.Supported() {
		return
	}
	safego.Go("settings.launch-at-login", func(context.Context) {
		if !login.Refresh() {
			return
		}
		p.onUI(func() {
			if p.Palette != nil {
				p.Refresh()
			}
		})
	})
}

func unavailableSettingsPage() *palette.View {
	return &palette.View{Title: "Settings", Placeholder: "Search Settings", Search: func(string) []search.Item { return nil }}
}
