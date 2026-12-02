package selection

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// summonReadTimeout bounds one read, so an app that stops answering cannot keep a question waiting.
const summonReadTimeout = 5 * time.Second

// Summon is one opening of the palette and the app it opened over. A question about a read binds to it.
type Summon struct {
	Generation uint64
	App        platform.WindowApp
	// Source is the window the keyboard goes back to before the read, where the OS has a focus port; elsewhere the
	// app in front keeps the keyboard once the palette hides.
	Source      platform.FocusTarget
	WindowTitle string
}

// DisplayName is the app's name for questions and messages, falling back to its identity.
func (s Summon) DisplayName() string {
	if s.App.Name != "" {
		return s.App.Name
	}
	if s.App.BundleID != "" {
		return s.App.BundleID
	}
	return "the app in front"
}

// SourceReader reads the text selected in a window: the engine Fix with AI and the extension API read through, so
// every selection read shares one reader and one clipboard save-and-restore.
type SourceReader interface {
	TextFrom(source platform.FocusTarget) (string, error)
}

// Handoff hides the palette without ending its summon while read runs, so the summon's app has the keyboard, then
// presents the palette again as it was. It returns ErrSummonChanged, without running read, when the palette is no
// longer presented over summon.
type Handoff interface {
	WhileAway(ctx context.Context, summon Summon, read func() error) error
}

// Namer names the app and window of a summon for the question about a read. It may leave both as they are.
type Namer func(ctx context.Context, summon Summon) Summon

// Summons records the app each summon of the palette opened over, and reads its selection only for a call bound to
// the summon still running. It never keeps any text.
type Summons struct {
	reader  SourceReader
	handoff Handoff
	namer   Namer
	mu      sync.Mutex
	next    uint64
	current *summonRecord
}

// summonRecord is one summon. Ending it cancels ctx, which ends every read still running for it.
type summonRecord struct {
	summon Summon
	ctx    context.Context
	cancel context.CancelFunc
	ended  bool
}

// NewSummons returns summons that read through reader while handoff gives the keyboard away. namer may be nil.
func NewSummons(reader SourceReader, handoff Handoff, namer Namer) *Summons {
	return &Summons{reader: reader, handoff: handoff, namer: namer}
}

// Begin ends the previous summon and records app and source, what the palette found in front as it opened. It only
// takes a lock: nothing is read and no process starts.
func (s *Summons) Begin(app platform.WindowApp, source platform.FocusTarget) {
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	defer s.mu.Unlock()
	s.endLocked()
	s.next++
	s.current = &summonRecord{summon: Summon{Generation: s.next, App: app, Source: source}, ctx: ctx, cancel: cancel}
}

// End ends the running summon at once: calls bound to it are refused from now on and its reads are cancelled.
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

// Current returns the running summon, with its app and window named for the question.
func (s *Summons) Current() (Summon, error) {
	s.mu.Lock()
	record := s.current
	s.mu.Unlock()
	if record == nil || s.hasEnded(record) || (record.summon.App.PID <= 0 && record.summon.Source.Window == "") {
		return Summon{}, ErrNoRecordedSource
	}
	if s.namer == nil {
		return record.summon, nil
	}
	return s.namer(record.ctx, record.summon), nil
}

// Read gives the keyboard to the app of summon, once summon is still the running one, reads its selection through
// the shared reader and gives the keyboard back to the palette. Text read after the summon ended is dropped.
func (s *Summons) Read(ctx context.Context, summon Summon) (string, error) {
	record, err := s.admit(summon)
	if err != nil {
		return "", err
	}
	readCtx, cancel := boundToSummon(ctx, record.ctx)
	defer cancel()
	var text string
	err = s.handoff.WhileAway(readCtx, record.summon, func() error {
		if s.hasEnded(record) {
			return ErrSummonChanged
		}
		var readErr error
		text, readErr = s.reader.TextFrom(record.summon.Source)
		return readErr
	})
	if s.hasEnded(record) {
		return "", ErrSummonChanged
	}
	if err != nil {
		return "", readError(err)
	}
	return text, nil
}

// admit returns the record of summon when it is still the running one.
func (s *Summons) admit(summon Summon) (*summonRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.current.ended || s.current.summon.Generation != summon.Generation {
		return nil, ErrSummonChanged
	}
	return s.current, nil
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

func (s *Summons) hasEnded(record *summonRecord) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return record.ended
}

// readError says, in the user's words, why the selection could not be read.
func readError(err error) error {
	switch {
	case errors.Is(err, platform.ErrProtectedTarget):
		return ErrProtectedField
	case errors.Is(err, platform.ErrDenied):
		return ErrSelectionDenied
	case errors.Is(err, platform.ErrConflict):
		return ErrSourceNotInFront
	}
	return err
}
