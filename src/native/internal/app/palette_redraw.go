package app

import (
	"sync"

	"github.com/pablopunk/nvm/native/internal/palette"
)

// paletteSet holds the palettes the app draws besides its own: the menu bar popovers and the extension windows. Their
// views read host state (file pictures, extension state) once per palette change, so a change of that state redraws
// every one of them. It is safe from any goroutine.
type paletteSet struct {
	mu   sync.Mutex
	pals map[*palette.Palette]struct{}
}

func (s *paletteSet) add(pal *palette.Palette) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pals == nil {
		s.pals = map[*palette.Palette]struct{}{}
	}
	s.pals[pal] = struct{}{}
}

func (s *paletteSet) remove(pal *palette.Palette) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.pals, pal)
}

func (s *paletteSet) redrawAll() {
	s.mu.Lock()
	pals := make([]*palette.Palette, 0, len(s.pals))
	for pal := range s.pals {
		pals = append(pals, pal)
	}
	s.mu.Unlock()
	for _, pal := range pals {
		pal.Redraw()
	}
}

// redrawPalettes has every palette the app draws read the host state its views show again, after that state changed
// outside the palettes: a file picture that arrived, the index's progress, an app that started. It is safe from any
// goroutine.
func (p *App) redrawPalettes() {
	if p.Palette != nil {
		p.Redraw()
	}
	p.otherPalettes.redrawAll()
}

// refreshShownPage runs the search of the page on top again, so the parts made once per result (detail panes, grid
// cells) show host state that changed. It is safe from any goroutine.
func (p *App) refreshShownPage() {
	if p.Palette != nil {
		p.Refresh()
	}
}
