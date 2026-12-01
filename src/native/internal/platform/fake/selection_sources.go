package fake

import (
	"context"
	"sync"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// SelectionSources names one source the test sets. Identify keeps the window the palette captured, as X11 does, and
// counts its calls; Current answers the source that has the keyboard now.
//
//	set.SelectionSources.SetCurrent(platform.SelectionSource{AppName: "Editor", PID: 7, Window: "w1"})
type SelectionSources struct {
	mu         sync.Mutex
	current    platform.SelectionSource
	err        error
	identified int
}

var _ platform.SelectionSources = (*SelectionSources)(nil)

// NewSelectionSources returns sources with nothing in front.
func NewSelectionSources() *SelectionSources { return &SelectionSources{err: platform.ErrNotFound} }

// SetCurrent makes source the one that has the keyboard.
func (s *SelectionSources) SetCurrent(source platform.SelectionSource) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current, s.err = source, nil
}

// Fail makes every call return err until SetCurrent.
func (s *SelectionSources) Fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
}

// Identify returns the current source.
func (s *SelectionSources) Identify(context.Context, platform.FocusTarget) (platform.SelectionSource, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.identified++
	return s.current, s.err
}

// Current returns the current source.
func (s *SelectionSources) Current(context.Context) (platform.SelectionSource, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current, s.err
}

// Identified is how many times Identify ran.
func (s *SelectionSources) Identified() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.identified
}
