package app

import (
	"github.com/pablopunk/nvm/native/internal/features/selection"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/real"
)

// extensionSelection is the one selected-text engine, over the app's clipboard, selection and paste ports: extensions
// (Fix with AI among them) and the built-in AI's read_selection read through it, so they share its reader and its
// clipboard save-and-restore. Its source is the window the palette was summoned from, so the keyboard goes back to the
// app the text came from.
func (p *App) extensionSelection() *selection.Engine {
	p.selectionEngineOnce.Do(func() {
		p.selectionEngine = selection.New(selection.Deps{
			Clock:         p.ports.Clock,
			Clipboard:     p.ports.Clipboard,
			SelectedText:  p.ports.SelectedText,
			SelectedFiles: real.NewSelectedFiles(p.ports.Helper),
			Paster:        p.ports.Paster,
			Focus:         p.focusOption(),
			Source:        p.summonedSource,
			History:       clipboardHistoryHold{p: p},
		})
	})
	return p.selectionEngine
}

// summonedSource is the window the palette was summoned from, or the zero target where none was recorded.
func (p *App) summonedSource() platform.FocusTarget {
	if p.Palette != nil {
		if source, known := p.Summoned(); known {
			return source
		}
	}
	record := p.windowFocus.load()
	if record.known {
		return platform.FocusTarget{PID: record.target.PID}
	}
	return platform.FocusTarget{}
}

// clipboardHistoryHold pauses the app's clipboard history while a guarded selection read borrows the clipboard. It
// looks the history up at each hold, as the history opens after the engine is made.
type clipboardHistoryHold struct {
	p *App
}

// Hold pauses the watcher of the open clipboard history, where one runs.
func (h clipboardHistoryHold) Hold() selection.HistoryLease {
	if clip := h.p.clip; clip != nil && clip.watcher != nil {
		return clip.watcher.Hold()
	}
	return noClipboardHistory{}
}

// noClipboardHistory is the lease while no clipboard history runs: there is nothing to pause.
type noClipboardHistory struct{}

func (noClipboardHistory) Own(uint64) {}
func (noClipboardHistory) Release()   {}
