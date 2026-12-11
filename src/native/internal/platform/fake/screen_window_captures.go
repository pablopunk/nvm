package fake

import (
	"context"
	"slices"
	"sync"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// ScreenWindows names the window shown with Show and records every resolve and every written capture. A capture writes
// nothing, unless DrawPicture was set: the text recognizer answers for the capture's path.
type ScreenWindows struct {
	mu            sync.Mutex
	window        platform.ScreenWindow
	shown         bool
	panelInFront  bool
	title         string
	resolveErr    error
	captureErr    error
	gone          bool
	duringCapture func()
	resolves      []platform.WindowApp
	captures      []ScreenWindowCapture
	discarded     int
	admission     *captureAdmission
	picture       []byte
	pictureFS     platform.FS
}

// captureAdmission holds a capture after its checks and before it is admitted, until released.
type captureAdmission struct {
	reached chan struct{}
	release chan struct{}
}

// ScreenWindowCapture is one written capture of a window.
type ScreenWindowCapture struct {
	Window platform.ScreenWindow
	Dst    string
}

var _ platform.ScreenWindows = (*ScreenWindows)(nil)

// NewScreenWindows returns screen windows with no window shown.
func NewScreenWindows() *ScreenWindows {
	return &ScreenWindows{}
}

// Show makes window the one a resolve over its app names.
func (s *ScreenWindows) Show(window platform.ScreenWindow) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.window, s.shown, s.gone, s.title, s.panelInFront = window, true, false, window.Title, false
}

// DrawPicture makes each capture write png to its path on fs, as the real port writes the window's picture.
func (s *ScreenWindows) DrawPicture(fs platform.FS, png []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pictureFS, s.picture = fs, png
}

// ShowPanelInFront puts a floating panel or a sheet of the shown window's app in front of it, so a resolve is
// ambiguous.
func (s *ScreenWindows) ShowPanelInFront() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.panelInFront = true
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

// ChangeDuringCapture runs change after the next capture's first check and before its second, as a window that
// changes while it is drawn.
func (s *ScreenWindows) ChangeDuringCapture(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.duringCapture = change
}

// FailResolve makes ResolveFront return err.
func (s *ScreenWindows) FailResolve(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resolveErr = err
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

// Resolves returns what each ResolveFront was asked, in order.
func (s *ScreenWindows) Resolves() []platform.WindowApp {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.resolves)
}

// Captures returns the written captures in order.
func (s *ScreenWindows) Captures() []ScreenWindowCapture {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.captures)
}

// Discarded counts the captures drawn and then thrown away because the window changed meanwhile.
func (s *ScreenWindows) Discarded() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.discarded
}

// ResolveFront names the shown window when app is its app.
func (s *ScreenWindows) ResolveFront(ctx context.Context, app platform.WindowApp) (platform.ScreenWindow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resolves = append(s.resolves, app)
	if err := ctx.Err(); err != nil {
		return platform.ScreenWindow{}, err
	}
	switch {
	case s.resolveErr != nil:
		return platform.ScreenWindow{}, s.resolveErr
	case app.PID == 0:
		return platform.ScreenWindow{}, platform.ErrConflict
	case !s.shown || s.window.PID != app.PID:
		return platform.ScreenWindow{}, platform.ErrNotFound
	case s.panelInFront:
		return platform.ScreenWindow{}, platform.ErrTargetAmbiguous
	}
	window := s.window
	window.Title = s.title
	return window, nil
}

// CaptureWindow checks window as the real port does, waits at a held admission, draws it, checks it again and records
// the capture unless the window changed or ctx ended meanwhile.
func (s *ScreenWindows) CaptureWindow(ctx context.Context, window platform.ScreenWindow, dst string) error {
	if err := s.check(window); err != nil {
		return err
	}
	s.waitAtAdmission()
	if err := ctx.Err(); err != nil {
		return err
	}
	s.runChangeDuringCapture()
	if err := s.check(window); err != nil {
		s.mu.Lock()
		s.discarded++
		s.mu.Unlock()
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pictureFS != nil {
		if err := s.pictureFS.WriteFile(dst, s.picture, 0o600); err != nil {
			return err
		}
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

func (s *ScreenWindows) runChangeDuringCapture() {
	s.mu.Lock()
	change := s.duringCapture
	s.duringCapture = nil
	s.mu.Unlock()
	if change != nil {
		change()
	}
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
