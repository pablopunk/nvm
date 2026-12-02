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
