// Package screentext reads the text of the window the palette opened over, for the built-in AI.
//
// Layer: features. A summon records only which window was in front, never its pixels. A read captures that window
// alone, reads its text on this machine and removes the picture; it runs only for a call bound to the summon still
// running, so a question asked before the palette closed or opened again reads nothing.
package screentext

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/pablopunk/nvm/native/internal/features/ocr"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// identifyTimeout bounds the naming of one summon's window; a summon that takes longer records none.
const identifyTimeout = 2 * time.Second

// readTimeout bounds one capture and its recognition.
const readTimeout = 30 * time.Second

// Summon is one opening of the palette and the window it opened over. A question about a read binds to it.
type Summon struct {
	Generation uint64
	Window     platform.ScreenWindow
}

// WindowReader captures one window alone and reads its text: the OCR service.
type WindowReader interface {
	Window(ctx context.Context, window platform.ScreenWindow, opts ocr.Options) (platform.TextResult, error)
}

// Summons records the window each summon of the palette opened over, and reads its text only for a call bound to the
// summon still running. It never keeps a picture or any text.
type Summons struct {
	windows platform.ScreenWindows
	reader  WindowReader
	mu      sync.Mutex
	next    uint64
	current *summonRecord
}

// summonRecord is one summon's window. settled closes once window or err is known; ending cancels ctx, which stops the
// naming and every read still running for it.
type summonRecord struct {
	generation uint64
	ctx        context.Context
	cancel     context.CancelFunc
	settled    chan struct{}
	window     platform.ScreenWindow
	err        error
	ended      bool
}

// NewSummons returns summons that name windows with windows and read them with reader.
func NewSummons(windows platform.ScreenWindows, reader WindowReader) *Summons {
	return &Summons{windows: windows, reader: reader}
}

// Begin ends the previous summon and names the window of hint, off the caller's thread, so the palette's first paint
// never waits for the window system. A read waits for the naming.
func (s *Summons) Begin(hint platform.ScreenWindowHint) {
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.endLocked()
	s.next++
	summon := &summonRecord{generation: s.next, ctx: ctx, cancel: cancel, settled: make(chan struct{})}
	s.current = summon
	s.mu.Unlock()
	safego.Go("screentext.summon", func(context.Context) { s.identify(summon, hint) })
}

func (s *Summons) identify(summon *summonRecord, hint platform.ScreenWindowHint) {
	ctx, cancel := context.WithTimeout(summon.ctx, identifyTimeout)
	defer cancel()
	window, err := s.windows.Identify(ctx, hint)
	s.mu.Lock()
	defer s.mu.Unlock()
	summon.window, summon.err = window, err
	close(summon.settled)
}

// End ends the running summon at once: calls bound to it are refused from now on and its reads are cancelled. It never
// waits for the window system.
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
	s.current.cancel()
}

// Current returns the running summon and the window it recorded, waiting for a naming still running.
func (s *Summons) Current() (Summon, error) {
	summon := s.running()
	if summon == nil {
		return Summon{}, ErrNoRecordedWindow
	}
	window, err := s.awaitWindow(summon)
	if err != nil {
		return Summon{}, ErrNoRecordedWindow
	}
	return Summon{Generation: summon.generation, Window: window}, nil
}

// Read captures the window of summon, once it is still the running one, and returns the text it shows. Text that
// arrives after the summon ended is dropped.
func (s *Summons) Read(ctx context.Context, summon Summon) (string, error) {
	current := s.running()
	if current == nil || current.generation != summon.Generation {
		return "", ErrSummonChanged
	}
	window, err := s.awaitWindow(current)
	if err != nil {
		return "", err
	}
	readCtx, cancel := boundToSummon(ctx, current.ctx)
	defer cancel()
	result, err := s.reader.Window(readCtx, window, ocr.Options{Timeout: readTimeout})
	if s.hasEnded(current) {
		return "", ErrSummonChanged
	}
	if err != nil {
		return "", readError(err)
	}
	return result.Text, nil
}

// boundToSummon is ctx, ended with the summon.
func boundToSummon(ctx, summon context.Context) (context.Context, context.CancelFunc) {
	readCtx, cancel := context.WithCancel(ctx)
	stopFollowing := context.AfterFunc(summon, cancel)
	return readCtx, func() {
		stopFollowing()
		cancel()
	}
}

func (s *Summons) running() *summonRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current
}

func (s *Summons) hasEnded(summon *summonRecord) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return summon.ended
}

// awaitWindow waits for summon's naming and returns its window, or ErrSummonChanged once the summon ended.
func (s *Summons) awaitWindow(summon *summonRecord) (platform.ScreenWindow, error) {
	select {
	case <-summon.settled:
	case <-summon.ctx.Done():
		return platform.ScreenWindow{}, ErrSummonChanged
	case <-time.After(identifyTimeout):
		return platform.ScreenWindow{}, ErrNoRecordedWindow
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if summon.ended {
		return platform.ScreenWindow{}, ErrSummonChanged
	}
	if summon.err != nil {
		return platform.ScreenWindow{}, ErrNoRecordedWindow
	}
	return summon.window, nil
}

// readError says, in the user's words, why the window's text could not be read.
func readError(err error) error {
	switch {
	case errors.Is(err, platform.ErrDenied):
		return ErrScreenDenied
	case errors.Is(err, platform.ErrTargetGone):
		return ErrWindowGone
	case errors.Is(err, platform.ErrUnsupported):
		return ErrScreenUnsupported
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	}
	return ErrScreenReadFailed
}
