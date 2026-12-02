package selection

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// summonCaptureTimeout bounds the hold of one summon's text field; a hold that takes longer counts as failed.
const summonCaptureTimeout = 2 * time.Second

// summonReadTimeout bounds one read, so an app that stops answering cannot keep a question waiting.
const summonReadTimeout = 3 * time.Second

// Summon is one opening of the palette and the text field it held. A question about a read binds to it.
type Summon struct {
	Generation uint64
	Source     platform.SelectionSource
}

// Summons holds the text field each summon of the palette opened over, from the summon's start to its end, and reads
// its selection only for a call bound to the summon still running. It never keeps any text.
type Summons struct {
	sources platform.SelectionSources
	mu      sync.Mutex
	next    uint64
	current *summonHold
}

// summonHold is one summon's capture. settled closes once hold or err is known; ending cancels ctx, which stops the
// capture and every read still running for it.
type summonHold struct {
	generation uint64
	front      platform.WindowApp
	ctx        context.Context
	cancel     context.CancelFunc
	settled    chan struct{}
	hold       platform.HeldSelection
	err        error
	ended      bool
}

// NewSummons returns summons over sources.
func NewSummons(sources platform.SelectionSources) *Summons {
	return &Summons{sources: sources}
}

// Begin ends the previous summon and holds the field of front, the app the caller found in front as the palette
// opened. The hold runs off the caller's thread; a read waits for it. An empty front holds nothing.
func (s *Summons) Begin(front platform.WindowApp) {
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	previous := s.endLocked()
	s.next++
	summon := &summonHold{generation: s.next, front: front, ctx: ctx, cancel: cancel, settled: make(chan struct{})}
	s.current = summon
	s.mu.Unlock()
	releaseOffThread(previous)
	safego.Go("selection.summon", func(context.Context) { s.capture(summon) })
}

func (s *Summons) capture(summon *summonHold) {
	ctx, cancel := context.WithTimeout(summon.ctx, summonCaptureTimeout)
	defer cancel()
	hold, err := s.sources.HoldFocused(ctx, summon.front)
	s.mu.Lock()
	defer s.mu.Unlock()
	if summon.ended {
		releaseOffThread(hold)
		hold, err = nil, ErrSummonChanged
	}
	summon.hold, summon.err = hold, err
	close(summon.settled)
}

// End ends the running summon at once: calls bound to it are refused from now on, its capture and reads are cancelled
// and its field is let go off the caller's thread, so a hide never waits for the OS.
func (s *Summons) End() {
	s.mu.Lock()
	hold := s.endLocked()
	s.mu.Unlock()
	releaseOffThread(hold)
}

// endLocked marks the running summon ended and returns the hold it still has, for the caller to release.
func (s *Summons) endLocked() platform.HeldSelection {
	if s.current == nil || s.current.ended {
		return nil
	}
	s.current.ended = true
	s.current.cancel()
	hold := s.current.hold
	s.current.hold = nil
	return hold
}

func releaseOffThread(hold platform.HeldSelection) {
	if hold != nil {
		safego.Go("selection.release", func(context.Context) { hold.Release() })
	}
}

// Current returns the running summon and the field it holds, waiting for a capture still running. Any capture
// failure refuses: there is no fallback to the app alone.
func (s *Summons) Current() (Summon, error) {
	summon := s.running()
	if summon == nil {
		return Summon{}, ErrNoRecordedSource
	}
	hold, err := s.awaitCapture(summon)
	if errors.Is(err, ErrSummonChanged) {
		return Summon{}, ErrNoRecordedSource
	}
	if err != nil {
		return Summon{}, captureError(err)
	}
	return Summon{Generation: summon.generation, Source: hold.Source()}, nil
}

// Read returns the text selected in the field of summon, once it is still the running one. A reply that arrives after
// the summon ended is dropped.
func (s *Summons) Read(ctx context.Context, summon Summon) (string, error) {
	current := s.running()
	if current == nil || current.generation != summon.Generation {
		return "", ErrSummonChanged
	}
	hold, err := s.awaitCapture(current)
	if err != nil {
		return "", captureError(err)
	}
	readCtx, cancel := boundToSummon(ctx, current.ctx)
	defer cancel()
	text, err := hold.ReadSelectedText(readCtx)
	if s.hasEnded(current) {
		return "", ErrSummonChanged
	}
	if err != nil {
		return "", captureError(err)
	}
	return text, nil
}

// boundToSummon is ctx, bounded by summonReadTimeout and ended with the summon.
func boundToSummon(ctx, summon context.Context) (context.Context, context.CancelFunc) {
	readCtx, cancel := context.WithTimeout(ctx, summonReadTimeout)
	stopFollowing := context.AfterFunc(summon, cancel)
	return readCtx, func() {
		stopFollowing()
		cancel()
	}
}

func (s *Summons) running() *summonHold {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current
}

func (s *Summons) hasEnded(summon *summonHold) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return summon.ended
}

// awaitCapture waits for summon's capture and returns its hold, or ErrSummonChanged once the summon ended.
func (s *Summons) awaitCapture(summon *summonHold) (platform.HeldSelection, error) {
	select {
	case <-summon.settled:
	case <-summon.ctx.Done():
		return nil, ErrSummonChanged
	case <-time.After(summonCaptureTimeout):
		return nil, ErrNoRecordedSource
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if summon.ended {
		return nil, ErrSummonChanged
	}
	return summon.hold, summon.err
}

// captureError says, in the user's words, why the field cannot be read.
func captureError(err error) error {
	switch {
	case errors.Is(err, platform.ErrProtectedTarget):
		return ErrProtectedField
	case errors.Is(err, platform.ErrTargetGone):
		return ErrHeldFieldGone
	case errors.Is(err, platform.ErrDenied):
		return ErrSelectionDenied
	case errors.Is(err, ErrSummonChanged), errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	}
	return ErrNoRecordedSource
}
