// Package screentext reads the text of the window the palette opened over, for the built-in AI.
//
// Layer: features. A summon records only which exact window was in front, never its pixels. A read captures that
// window alone, reads its text on this machine and removes the picture; it runs only for a call bound to the summon
// still running, so a question asked before the palette closed or opened again reads nothing.
package screentext

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/pablopunk/nvm/native/internal/features/ocr"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// sampleTimeout bounds the summon's sampling of its window; a summon that takes longer records none.
const sampleTimeout = 300 * time.Millisecond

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

// summonRecord is one summon's window, or why it has none. reads are the cancels of the reads running for it; ending
// the summon calls each one before End returns.
type summonRecord struct {
	generation uint64
	window     platform.ScreenWindow
	err        error
	ended      bool
	reads      map[uint64]context.CancelFunc
	nextRead   uint64
}

// NewSummons returns summons that sample windows with windows and read them with reader.
func NewSummons(windows platform.ScreenWindows, reader WindowReader) *Summons {
	return &Summons{windows: windows, reader: reader}
}

// Begin ends the previous summon and samples the exact window in front of app before it returns, from the window list
// alone, so the window named later is the one in front at the summon and no other.
func (s *Summons) Begin(app platform.WindowApp) {
	ctx, cancel := context.WithTimeout(context.Background(), sampleTimeout)
	defer cancel()
	s.mu.Lock()
	s.endLocked()
	s.mu.Unlock()
	window, err := s.windows.Front(ctx, app)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.endLocked()
	s.next++
	s.current = &summonRecord{generation: s.next, window: window, err: err, reads: map[uint64]context.CancelFunc{}}
}

// End ends the running summon at once: calls bound to it are refused from now on, and every read running for it is
// cancelled before End returns. It never waits for the window system.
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
	for _, cancel := range s.current.reads {
		cancel()
	}
	clear(s.current.reads)
}

// Current returns the running summon and the exact window it recorded.
func (s *Summons) Current() (Summon, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.current.ended || s.current.err != nil {
		return Summon{}, ErrNoRecordedWindow
	}
	return Summon{Generation: s.current.generation, Window: s.current.window}, nil
}

// Read captures the window of summon, once it is still the running one, and returns the text it shows. Text that
// arrives after the summon ended is dropped.
func (s *Summons) Read(ctx context.Context, summon Summon) (string, error) {
	record, readCtx, release, err := s.admitRead(ctx, summon)
	if err != nil {
		return "", err
	}
	defer release()
	result, err := s.reader.Window(readCtx, record.window, ocr.Options{Timeout: readTimeout})
	if s.hasEnded(record) {
		return "", ErrSummonChanged
	}
	if err != nil {
		return "", readError(err)
	}
	return result.Text, nil
}

// admitRead registers a read of summon under the summon's lock, so an End that returns has cancelled it.
func (s *Summons) admitRead(ctx context.Context, summon Summon) (*summonRecord, context.Context, func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record := s.current
	if record == nil || record.ended || record.generation != summon.Generation {
		return nil, nil, nil, ErrSummonChanged
	}
	if record.err != nil {
		return nil, nil, nil, ErrNoRecordedWindow
	}
	readCtx, cancel := context.WithCancel(ctx)
	record.nextRead++
	id := record.nextRead
	record.reads[id] = cancel
	release := func() {
		s.mu.Lock()
		delete(record.reads, id)
		s.mu.Unlock()
		cancel()
	}
	return record, readCtx, release, nil
}

func (s *Summons) hasEnded(record *summonRecord) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return record.ended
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
