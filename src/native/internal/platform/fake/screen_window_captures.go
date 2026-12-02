package fake

import (
	"context"
	"slices"
	"sync"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// ScreenWindows names the window shown with Show and records every capture. A capture writes nothing: the text
// recognizer answers for the capture's path.
type ScreenWindows struct {
	mu         sync.Mutex
	window     platform.ScreenWindow
	shown      bool
	title      string
	frontErr   error
	captureErr error
	gone       bool
	apps       []platform.WindowApp
	captures   []ScreenWindowCapture
	admission  *captureAdmission
}

// captureAdmission holds a capture after its checks and before it is admitted, until released.
type captureAdmission struct {
	reached chan struct{}
	release chan struct{}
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
	s.window, s.shown, s.gone, s.title = window, true, false, window.Title
}

// Close makes later captures of the shown window fail with ErrTargetGone.
func (s *ScreenWindows) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gone = true
}

// Retitle gives the shown window another title, as a tab switch does.
func (s *ScreenWindows) Retitle(title string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.title = title
}

// FailFront makes Front return err.
func (s *ScreenWindows) FailFront(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frontErr = err
}

// FailCapture makes captures return err, as a refused Screen Recording access does.
func (s *ScreenWindows) FailCapture(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.captureErr = err
}

// HoldCaptureAdmission makes the next capture stop after its checks, just before it would start: reached closes there,
// and the capture goes on once release is called.
func (s *ScreenWindows) HoldCaptureAdmission() (reached <-chan struct{}, release func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	admission := &captureAdmission{reached: make(chan struct{}), release: make(chan struct{})}
	s.admission = admission
	return admission.reached, func() { close(admission.release) }
}

// Apps returns what each Front was asked, in order.
func (s *ScreenWindows) Apps() []platform.WindowApp {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.apps)
}

// Captures returns the recorded captures in order.
func (s *ScreenWindows) Captures() []ScreenWindowCapture {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.captures)
}

// Front names the shown window when app is its app.
func (s *ScreenWindows) Front(ctx context.Context, app platform.WindowApp) (platform.ScreenWindow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.apps = append(s.apps, app)
	if err := ctx.Err(); err != nil {
		return platform.ScreenWindow{}, err
	}
	if s.frontErr != nil {
		return platform.ScreenWindow{}, s.frontErr
	}
	if app.PID == 0 {
		return platform.ScreenWindow{}, platform.ErrConflict
	}
	if !s.shown || s.window.PID != app.PID {
		return platform.ScreenWindow{}, platform.ErrNotFound
	}
	return s.window, nil
}

// CaptureWindow checks window as the real port does, waits at a held admission, then records the capture unless ctx
// ended meanwhile.
func (s *ScreenWindows) CaptureWindow(ctx context.Context, window platform.ScreenWindow, dst string) error {
	if err := s.check(window); err != nil {
		return err
	}
	s.waitAtAdmission()
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	s.captures = append(s.captures, ScreenWindowCapture{Window: window, Dst: dst})
	return nil
}

func (s *ScreenWindows) check(window platform.ScreenWindow) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.captureErr != nil:
		return s.captureErr
	case s.gone || window.PID != s.window.PID || window.Number != s.window.Number || window.Launch != s.window.Launch:
		return platform.ErrTargetGone
	case window.Title != s.title:
		return platform.ErrTargetChanged
	}
	return nil
}

func (s *ScreenWindows) waitAtAdmission() {
	s.mu.Lock()
	admission := s.admission
	s.admission = nil
	s.mu.Unlock()
	if admission != nil {
		close(admission.reached)
		<-admission.release
	}
}
