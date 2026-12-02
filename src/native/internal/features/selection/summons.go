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

// summonHold is one summon's capture: settled closes once hold or err is known.
type summonHold struct {
	generation uint64
	settled    chan struct{}
	hold       platform.HeldSelection
	err        error
	ended      bool
}

// NewSummons returns summons over sources.
func NewSummons(sources platform.SelectionSources) *Summons {
	return &Summons{sources: sources}
}

// Begin ends the previous summon and holds the field in front for a new one. The hold runs off the caller's thread; a
// read waits for it.
func (s *Summons) Begin() {
	s.mu.Lock()
	s.endLocked()
	s.next++
	summon := &summonHold{generation: s.next, settled: make(chan struct{})}
	s.current = summon
	s.mu.Unlock()
	safego.Go("selection.summon", func(context.Context) { s.capture(summon) })
}

func (s *Summons) capture(summon *summonHold) {
	ctx, cancel := context.WithTimeout(context.Background(), summonCaptureTimeout)
	defer cancel()
	hold, err := s.sources.HoldFocused(ctx)
	s.mu.Lock()
	defer s.mu.Unlock()
	if summon.ended {
		releaseHold(hold)
		hold = nil
		err = ErrSummonChanged
	}
	summon.hold, summon.err = hold, err
	close(summon.settled)
}

// End ends the running summon and lets its field go. Calls bound to it are refused from now on.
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
	releaseHold(s.current.hold)
}

func releaseHold(hold platform.HeldSelection) {
	if hold != nil {
		hold.Release()
	}
}

// Current returns the running summon and the field it holds, waiting for a capture still running. Any capture
// failure refuses: there is no fallback to the app alone.
func (s *Summons) Current() (Summon, error) {
	summon := s.running()
	if summon == nil {
		return Summon{}, ErrNoRecordedSource
	}
	ended, err := s.awaitCapture(summon)
	if ended {
		return Summon{}, ErrNoRecordedSource
	}
	if err != nil {
		return Summon{}, captureError(err)
	}
	return Summon{Generation: summon.generation, Source: summon.hold.Source()}, nil
}

// Read returns the text selected in the field of summon, once it is still the running one.
func (s *Summons) Read(ctx context.Context, summon Summon) (string, error) {
	current := s.running()
	if current == nil || current.generation != summon.Generation {
		return "", ErrSummonChanged
	}
	ended, err := s.awaitCapture(current)
	if ended {
		return "", ErrSummonChanged
	}
	if err != nil {
		return "", captureError(err)
	}
	text, err := current.hold.ReadSelectedText(ctx)
	if err != nil {
		return "", s.readError(current, err)
	}
	return text, nil
}

func (s *Summons) running() *summonHold {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current
}

// awaitCapture waits for summon's capture and reports whether the summon ended and why its capture failed.
func (s *Summons) awaitCapture(summon *summonHold) (ended bool, err error) {
	select {
	case <-summon.settled:
	case <-time.After(summonCaptureTimeout):
		return false, ErrNoRecordedSource
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return summon.ended, summon.err
}

func (s *Summons) readError(summon *summonHold, err error) error {
	s.mu.Lock()
	ended := summon.ended
	s.mu.Unlock()
	if ended {
		return ErrSummonChanged
	}
	return captureError(err)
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
