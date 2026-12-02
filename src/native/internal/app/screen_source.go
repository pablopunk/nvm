package app

import (
	"os"

	"github.com/pablopunk/nvm/native/internal/ai/tools"
	"github.com/pablopunk/nvm/native/internal/features/ocr"
	"github.com/pablopunk/nvm/native/internal/features/screentext"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// screenWindowReader is the OCR service the screen read captures and recognizes one window with.
func (p *App) screenWindowReader() *ocr.Service {
	return ocr.New(ocr.Deps{Text: p.ports.Text, Windows: p.ports.ScreenWindows, FS: p.ports.FS, TempDir: os.TempDir()})
}

// screenReadable reports whether this computer can capture the window a summon opened over and read its text.
func (p *App) screenReadable() bool {
	return p.ports.ScreenWindows != nil && p.screenWindowReader().Availability(p.ports.Capabilities).Window
}

// screenSummons is the window each summon opened over, made on first use.
func (p *App) screenSummons() *screentext.Summons {
	p.screenSummonsOnce.Do(func() {
		p.screenTextSummons = screentext.NewSummons(p.ports.ScreenWindows, p.screenWindowReader())
	})
	return p.screenTextSummons
}

// beginScreenSummon records which window front had as the palette opened, and no pixels. A palette shown again over
// itself keeps the summon it has.
func (p *App) beginScreenSummon(front platform.WindowApp) {
	if !p.screenReadable() || (p.Palette != nil && p.Presented()) {
		return
	}
	p.screenSummons().Begin(p.screenWindowHint(front))
}

// screenWindowHint is front with the window the palette took the keyboard from, where it takes it (X11). There the
// palette's own capture is the only record of the app in front, so it names the app too.
func (p *App) screenWindowHint(front platform.WindowApp) platform.ScreenWindowHint {
	hint := platform.ScreenWindowHint{App: front}
	if p.Palette == nil {
		return hint
	}
	if focus, known := p.Summoned(); known {
		hint.Window = focus.Window
		if hint.App.PID == 0 {
			hint.App.PID = focus.PID
		}
	}
	return hint
}

// endScreenSummon ends the summon as the palette starts to hide: questions asked in it read nothing from now on.
func (p *App) endScreenSummon() {
	if p.screenReadable() {
		p.screenSummons().End()
	}
}

// aiScreen is the text on screen the built-in AI may read, or nil where this computer cannot read it.
func (p *App) aiScreen() tools.Screen {
	if !p.screenReadable() {
		return nil
	}
	return p.screenSummons()
}
