package app

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/desktop"
	"github.com/pablopunk/nvm/native/internal/safego"
	"github.com/pablopunk/nvm/native/internal/search"
)

// desktopCommands are the commands the running desktop adds. They are found by search only: the app keeps the desktop in
// step on its own, so there is no root row.
func (p *App) desktopCommands() []command {
	var commands []command
	for _, c := range p.desktopSession().Commands() {
		commands = append(commands, command{
			ID: c.ID, Title: c.Title, Subtitle: c.Subtitle, Keywords: c.Keywords, Icon: c.Icon,
			Hidden: true, Dismiss: search.DismissNever, Run: func(h search.Host) { p.runDesktopCommand(h, c) },
		})
	}
	return commands
}

func (p *App) runDesktopCommand(h search.Host, c desktop.Command) {
	safego.Go("desktop.command", func(ctx context.Context) {
		result := c.Run(ctx)
		p.onUI(func() {
			if result.OwnershipChanged {
				p.resumeShortcutBindings()
			}
			if result.Sync {
				p.requestDesktopSync()
			}
			h.Toast(result.Message)
		})
	})
}
