package app

import (
	"context"

	"github.com/egoist/mygo"

	clipboardbuiltin "github.com/pablopunk/nvm/native/internal/ext/builtins/clipboard"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// followClipboardHistoryOnItsPage refreshes the open Clipboard History page each time the history changes, so a copy
// the watcher records after the page opened shows on it. Quitting stops it.
func (p *App) followClipboardHistoryOnItsPage() {
	if p.clip == nil || p.Palette == nil {
		return
	}
	changes, cancel := p.clip.history.Subscribe()
	stop := make(chan struct{})
	safego.Go("clipboard.page.follow", func(context.Context) {
		for {
			select {
			case <-stop:
				return
			case <-changes:
				p.NotifyTopDataChanged(clipboardbuiltin.ID)
			}
		}
	})
	mygo.App.OnQuit(func() {
		cancel()
		close(stop)
	})
}
