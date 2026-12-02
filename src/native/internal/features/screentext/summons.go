// Package screentext reads the text of the window the palette opened over, for the built-in AI.
//
// Layer: features. A summon records only the app the palette already found in front, and does no other work, so the
// palette's first paint never waits on the window system. A read's question resolves that app's frontmost window off
// the UI thread, and the read captures that window alone, reads its text on this machine and removes the picture. Both
// run only for a call bound to the summon still running, so a question asked before the palette closed or opened again
// reads nothing.
package screentext

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/pablopunk/nvm/native/internal/features/ocr"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// resolveTimeout bounds the naming of the window a question asks about.
const resolveTimeout = 5 * time.Second

// readTimeout bounds one capture and its recognition.
const readTimeout = 30 * time.Second

// Summon is one opening of the palette and the app it opened over. A question about a read binds to it; Window is the
// window the question named, once resolved.
type Summon struct {
	Generation uint64
	App        platform.WindowApp
	Window     platform.ScreenWindow
}

// WindowReader captures one window alone and reads its text: the OCR service.
type WindowReader interface {
	Window(ctx context.Context, window platform.ScreenWindow, opts ocr.Options) (platform.TextResult, error)
}

// Summons records the app each summon of the palette opened over, and resolves and reads its window only for a call
// bound to the summon still running. It never keeps a picture or any text.
type Summons struct {
	windows platform.ScreenWindows
	reader  WindowReader
	mu      sync.Mutex
	next    uint64
	current *summonRecord
}

// summonRecord is one summon's app. calls are the cancels of the resolves and reads running for it; ending the summon
// calls each one before End returns.
type summonRecord struct {
	generation uint64
	app        platform.WindowApp
	ended      bool
	calls      map[uint64]context.CancelFunc
	nextCall   uint64
}

// NewSummons returns summons that resolve and capture windows with windows and read them with reader.
func NewSummons(windows platform.ScreenWindows, reader WindowReader) *Summons {
	return &Summons{windows: windows, reader: reader}
}

// Begin ends the previous summon and records app, the app the palette found in front. It only takes a lock: it never
// starts a process or waits for the window system.
func (s *Summons) Begin(app platform.WindowApp) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.endLocked()
	s.next++
	s.current = &summonRecord{generation: s.next, app: app, calls: map[uint64]context.CancelFunc{}}
}

// End ends the running summon at once: calls bound to it are refused from now on, and every resolve or read running
// for it is cancelled before End returns. It never waits for the window system.
func (s *Summons) End() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.endLocked()
}

func (s *Summons) endLocked() {
	if s.current == nil || s.current.ended {
		return
	}
	s.current.ended = true
	for _, cancel := range s.current.calls {
		cancel()
	}
	clear(s.current.calls)
}

// Current returns the running summon and the app it recorded.
func (s *Summons) Current() (Summon, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.current.ended || s.current.app.PID <= 0 {
		return Summon{}, ErrNoRecordedApp
	}
	return Summon{Generation: s.current.generation, App: s.current.app}, nil
}

// Resolve names the frontmost window of summon's app, once summon is still the running one, for the question about a
// read. It runs on the caller's goroutine, never the UI thread's, and starts no capture.
func (s *Summons) Resolve(ctx context.Context, summon Summon) (Summon, error) {
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()
	record, callCtx, release, err := s.admit(ctx, summon)
	if err != nil {
		return Summon{}, err
	}
	defer release()
	window, err := s.windows.ResolveFront(callCtx, record.app)
	if s.hasEnded(record) {
		return Summon{}, ErrSummonChanged
	}
	if err != nil {
		return Summon{}, resolveError(err)
	}
	summon.Window = window
	return summon, nil
}

// Read captures the window summon resolved, once summon is still the running one, and returns the text it shows. Text
// that arrives after the summon ended is dropped.
func (s *Summons) Read(ctx context.Context, summon Summon) (string, error) {
	if summon.Window.Number == 0 {
		return "", ErrNoRecordedApp
	}
	record, callCtx, release, err := s.admit(ctx, summon)
	if err != nil {
		return "", err
	}
	defer release()
	result, err := s.reader.Window(callCtx, summon.Window, ocr.Options{Timeout: readTimeout})
	if s.hasEnded(record) {
		return "", ErrSummonChanged
	}
	if err != nil {
		return "", readError(err)
	}
	return result.Text, nil
}

// admit registers a call bound to summon under the summon's lock, so an End that returns has cancelled it.
func (s *Summons) admit(ctx context.Context, summon Summon) (*summonRecord, context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record := s.current
	if record == nil || record.ended || record.generation != summon.Generation {
		return nil, nil, nil, ErrSummonChanged
	}
	if record.app.PID <= 0 {
		return nil, nil, nil, ErrNoRecordedApp
	}
	callCtx, cancel := context.WithCancel(ctx)
	record.nextCall++
	id := record.nextCall
	record.calls[id] = cancel
	release := func() {
		s.mu.Lock()
		delete(record.calls, id)
		s.mu.Unlock()
		cancel()
	}
	return record, callCtx, release, nil
}

func (s *Summons) hasEnded(record *summonRecord) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return record.ended
}

// resolveError says, in the user's words, why no window could be named for the question.
func resolveError(err error) error {
	switch {
	case errors.Is(err, platform.ErrTargetAmbiguous), errors.Is(err, platform.ErrNotFound):
		return ErrBringWindowToFront
	case errors.Is(err, platform.ErrConflict):
		return ErrNoRecordedApp
	}
	return readError(err)
}

// readError says, in the user's words, why the window's text could not be read.
func readError(err error) error {
	switch {
	case errors.Is(err, platform.ErrDenied):
		return ErrScreenDenied
	case errors.Is(err, platform.ErrTargetGone):
		return ErrWindowGone
	case errors.Is(err, platform.ErrTargetChanged):
		return ErrWindowChanged
	case errors.Is(err, platform.ErrUnsupported):
		return ErrScreenUnsupported
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	}
	return ErrScreenReadFailed
}
