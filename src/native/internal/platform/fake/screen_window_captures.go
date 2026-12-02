package fake

import (
	"context"
	"slices"
	"sync"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// ScreenWindows names the window shown with Show and records every identify and capture. A capture writes nothing:
// the file system is not involved, and the text recognizer answers for the capture's path.
type ScreenWindows struct {
	mu          sync.Mutex
	window      platform.ScreenWindow
	shown       bool
	identifyErr error
	captureErr  error
	gone        bool
	hints       []platform.ScreenWindowHint
	captures    []ScreenWindowCapture
}

// ScreenWindowCapture is one recorded capture of a window.
type ScreenWindowCapture struct {
	Window platform.ScreenWindow
	Dst    string
}

var _ platform.ScreenWindows = (*ScreenWindows)(nil)

// NewScreenWindows returns screen windows with no window shown.
func NewScreenWindows() *ScreenWindows {
	return &ScreenWindows{}
}

// Show makes window the one a summon over its app names.
func (s *ScreenWindows) Show(window platform.ScreenWindow) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.window, s.shown, s.gone = window, true, false
}

// Close makes later captures of the shown window fail with ErrTargetGone.
func (s *ScreenWindows) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gone = true
}

// FailIdentify makes identify return err.
func (s *ScreenWindows) FailIdentify(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.identifyErr = err
}

// FailCapture makes captures return err, as a refused Screen Recording access does.
func (s *ScreenWindows) FailCapture(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.captureErr = err
}

// Hints returns what each identify was asked, in order.
func (s *ScreenWindows) Hints() []platform.ScreenWindowHint {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.hints)
}

// Captures returns the recorded captures in order.
func (s *ScreenWindows) Captures() []ScreenWindowCapture {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.captures)
}

// Identify names the shown window when hint names its app.
func (s *ScreenWindows) Identify(ctx context.Context, hint platform.ScreenWindowHint) (platform.ScreenWindow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hints = append(s.hints, hint)
	if err := ctx.Err(); err != nil {
		return platform.ScreenWindow{}, err
	}
	if s.identifyErr != nil {
		return platform.ScreenWindow{}, s.identifyErr
	}
	if hint.App.PID == 0 {
		return platform.ScreenWindow{}, platform.ErrConflict
	}
	if !s.shown || s.window.PID != hint.App.PID {
		return platform.ScreenWindow{}, platform.ErrNotFound
	}
	return s.window, nil
}

// CaptureWindow records the capture of window when it is still the shown one.
func (s *ScreenWindows) CaptureWindow(ctx context.Context, window platform.ScreenWindow, dst string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.captureErr != nil {
		return s.captureErr
	}
	if s.gone || window != s.window {
		return platform.ErrTargetGone
	}
	s.captures = append(s.captures, ScreenWindowCapture{Window: window, Dst: dst})
	return nil
}
