package app

import (
	"context"
	"sync"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/tools"
	"github.com/pablopunk/nvm/native/internal/features/selection"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// selectionSourceTimeout bounds one identification; the helper's accessibility read is the slow part on macOS.
const selectionSourceTimeout = 2 * time.Second

// summonSource is the app, window and text field the palette was last summoned over: identity only, never text. The
// identification runs off the UI thread, so a read waits for one still running.
type summonSource struct {
	mu         sync.Mutex
	source     platform.SelectionSource
	known      bool
	generation int
	settled    chan struct{}
	ai         *selection.Targeted
}

// begin starts a new identification and forgets the previous source.
func (s *summonSource) begin() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generation++
	s.source, s.known = platform.SelectionSource{}, false
	s.settled = make(chan struct{})
	return s.generation
}

// finish stores the identification of generation, unless a newer summon began meanwhile.
func (s *summonSource) finish(generation int, source platform.SelectionSource, known bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation != s.generation {
		return
	}
	s.source, s.known = source, known
	close(s.settled)
}

// load returns the recorded source, waiting up to selectionSourceTimeout for an identification still running.
func (s *summonSource) load() (platform.SelectionSource, bool) {
	s.mu.Lock()
	settled := s.settled
	s.mu.Unlock()
	if settled != nil {
		select {
		case <-settled:
		case <-time.After(selectionSourceTimeout):
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.source, s.known
}

// recordSelectionSourceOnSummon identifies what the palette is being summoned over, before it takes the keyboard. A
// palette shown again over itself keeps the source it has.
func (p *App) recordSelectionSourceOnSummon() {
	if p.ports.SelectionSources == nil || (p.Palette != nil && p.Presented()) {
		return
	}
	captured := p.summonedWindow()
	generation := p.summonSource.begin()
	safego.Go("selection.source", func(ctx context.Context) {
		ctx, cancel := context.WithTimeout(ctx, selectionSourceTimeout)
		defer cancel()
		source, err := p.ports.SelectionSources.Identify(ctx, captured)
		if err != nil {
			logx.Default().Debug("selection.source.unknown", logx.F{"error": err.Error()})
		}
		p.summonSource.finish(generation, source, err == nil && source.Known())
	})
}

// summonedWindow is the window the palette captured before it took the keyboard, or the zero target where it captures
// none.
func (p *App) summonedWindow() platform.FocusTarget {
	if p.Palette == nil {
		return platform.FocusTarget{}
	}
	window, _ := p.Summoned()
	return window
}

// aiSelection is the selected text the built-in AI may read and replace, or nil where this computer cannot read it.
func (p *App) aiSelection() tools.Selection {
	if !p.ports.Capabilities.Supported(platform.CapabilitySelectionCopy) || p.ports.SelectionSources == nil {
		return nil
	}
	p.summonSource.mu.Lock()
	defer p.summonSource.mu.Unlock()
	if p.summonSource.ai == nil {
		p.summonSource.ai = selection.NewTargeted(selection.TargetedDeps{
			Clock:        p.ports.Clock,
			Clipboard:    p.ports.Clipboard,
			SelectedText: p.ports.SelectedText,
			Paster:       p.pasterForAVisitedSource(),
			Focus:        p.focusOption(),
			Sources:      p.ports.SelectionSources,
			Recorded:     p.summonSource.load,
			VisitSource:  p.keepPaletteOpenWhileAway,
		})
	}
	return p.summonSource.ai
}

// pasterForAVisitedSource is the paste port for a source that has the keyboard while the palette stays open. The
// lease's rule that the palette is hidden gives way to the targeted selection's own check, made just before the paste,
// that the recorded window has the keyboard.
func (p *App) pasterForAVisitedSource() platform.Paster {
	if p.pasteLeases != nil {
		return p.pasteLeases.inner
	}
	return p.ports.Paster
}

// keepPaletteOpenWhileAway runs run while the keyboard visits the source app, with the palette kept open.
func (p *App) keepPaletteOpenWhileAway(run func() error) error {
	if p.Palette == nil {
		return run()
	}
	return p.KeepOpenWhileAway(run)
}
