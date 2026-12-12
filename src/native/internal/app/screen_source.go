package app

import (
	"os"
	"path/filepath"

	"github.com/pablopunk/nvm/native/internal/ai/tools"
	"github.com/pablopunk/nvm/native/internal/features/ocr"
	"github.com/pablopunk/nvm/native/internal/features/screentext"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// screenReadDir is the app's private folder for window captures while their text is read; never a shared temp folder.
func screenReadDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(userCacheDir(home), appFolderSlug, "screen-reads")
}

// screenWindowReader is the OCR service the screen read captures and recognizes one window with.
func (p *App) screenWindowReader() *ocr.Service {
	return ocr.New(ocr.Deps{Text: p.ports.Text, Windows: p.ports.ScreenWindows, FS: p.ports.FS, WindowCaptureDir: screenReadDir(), TempDir: screenReadDir()})
}

// clearScreenReadResidue removes the captures a crash left, before any read runs. Every OCR read (window, screen or
// clipboard picture) captures into screenReadDir, so it runs wherever this computer can recognize text at all.
func (p *App) clearScreenReadResidue() {
	if p.ports.FS != nil && p.screenOCR().Availability(p.ports.Capabilities).Image {
		ocr.ClearWindowCaptures(p.ports.FS, screenReadDir())
	}
}

// screenReadable reports whether this computer can capture the window a summon opened over and read its text.
func (p *App) screenReadable() bool {
	return p.ports.ScreenWindows != nil && p.screenWindowReader().Availability(p.ports.Capabilities).Window
}

// screenSummons is the app each summon opened over, made on first use.
func (p *App) screenSummons() *screentext.Summons {
	p.screenSummonsOnce.Do(func() {
		p.screenTextSummons = screentext.NewSummons(p.ports.ScreenWindows, p.screenWindowReader())
	})
	return p.screenTextSummons
}

// beginScreenSummon records front, the app the palette already found in front, and does nothing else: no process
// starts and nothing waits on the window system, so the palette's first paint never does. A palette shown again over
// itself keeps the summon it has.
func (p *App) beginScreenSummon(front platform.WindowApp) {
	if !p.screenReadable() || (p.Palette != nil && p.Presented()) {
		return
	}
	p.screenSummons().Begin(front)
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
