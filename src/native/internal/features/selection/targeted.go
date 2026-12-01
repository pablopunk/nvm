package selection

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// TargetedDeps are the ports a Targeted selection runs on. Recorded returns the source the palette identified at
// summon. VisitSource keeps the palette open while run lets the keyboard visit the source, then gives it back to the
// palette. Focus is nil where the palette keeps the keyboard while it is shown; only accessibility reads and writes run
// there, since a copy or paste gesture would reach the palette instead of the source.
type TargetedDeps struct {
	Clock        platform.Clock
	Clipboard    platform.Clipboard
	SelectedText platform.SelectedText
	Paster       platform.Paster
	Focus        platform.Focus
	Sources      platform.SelectionSources
	Recorded     func() (platform.SelectionSource, bool)
	VisitSource  func(run func() error) error
	RestoreDelay time.Duration
}

// Reading is one read of the selection: the text, where it was read, and the digest a replacement checks against.
type Reading struct {
	Text   string
	Source platform.SelectionSource
	Digest string
}

// Targeted reads and replaces the selection of the source recorded at summon, and nothing else: before each read or
// replacement it checks that the recorded app, window and control still have the keyboard, and a replacement also
// checks that the selection still holds the text that was read.
type Targeted struct {
	deps   TargetedDeps
	mu     sync.Mutex
	reader *Reader
	last   Reading
}

// NewTargeted returns a targeted selection over deps.
func NewTargeted(deps TargetedDeps) *Targeted {
	return &Targeted{deps: deps, reader: NewReader(deps.Clock, deps.Clipboard, deps.SelectedText, deps.Focus)}
}

// Source returns the source recorded at summon.
func (t *Targeted) Source() (platform.SelectionSource, bool) {
	source, known := t.deps.Recorded()
	return source, known && source.Known()
}

// Read returns the text selected in the recorded source. The clipboard is put back as it was.
func (t *Targeted) Read(ctx context.Context) (Reading, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	source, known := t.Source()
	if !known {
		return Reading{}, ErrNoRecordedSource
	}
	var text string
	err := t.deps.VisitSource(func() error {
		if err := t.reachSource(ctx, source); err != nil {
			return err
		}
		var err error
		text, err = t.readFocused()
		return err
	})
	if err != nil {
		return Reading{}, err
	}
	t.last = Reading{Text: text, Source: source, Digest: DigestOf(text)}
	return t.last, nil
}

// Replace puts text in place of the selection the last Read returned, once the recorded source still has the keyboard
// and its selection still holds the text that was read. Accessibility is asked first; the paste gesture runs only where
// the keyboard can visit the source.
func (t *Targeted) Replace(ctx context.Context, text string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	source, known := t.Source()
	if !known {
		return ErrNoRecordedSource
	}
	if t.last.Text == "" || t.last.Source != source {
		return ErrNothingRead
	}
	expected := t.last.Digest
	return t.deps.VisitSource(func() error {
		if err := t.reachSource(ctx, source); err != nil {
			return err
		}
		current, err := t.readFocused()
		if err != nil {
			return err
		}
		if DigestOf(current) != expected {
			return ErrSelectionChanged
		}
		if err := t.replaceFocused(ctx, source, text); err != nil {
			return err
		}
		t.last = Reading{}
		return nil
	})
}

// reachSource gives the keyboard to the recorded window where the OS can, then checks that the recorded app, window and
// control have it.
func (t *Targeted) reachSource(ctx context.Context, source platform.SelectionSource) error {
	if t.deps.Focus != nil {
		if err := restoreSource(t.deps.Clock, t.deps.Focus, platform.FocusTarget{Window: source.Window, PID: source.PID}); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	current, err := t.deps.Sources.Current(ctx)
	if err != nil || !source.SameTarget(current) {
		return ErrTargetChanged
	}
	return nil
}

// readFocused reads the selection of the source that has the keyboard: accessibility first, then the copy gesture where
// the keyboard is the source's.
func (t *Targeted) readFocused() (string, error) {
	t.reader.mu.Lock()
	defer t.reader.mu.Unlock()
	if text := t.reader.readAccessible(); text != "" {
		return text, nil
	}
	if t.deps.Focus == nil {
		return "", nil
	}
	return t.reader.copyFocusedSelection()
}

// replaceFocused replaces the selection of the source that has the keyboard.
func (t *Targeted) replaceFocused(ctx context.Context, source platform.SelectionSource, text string) error {
	if accessible, ok := t.deps.SelectedText.(platform.AccessibleReplacement); ok {
		replaced, err := accessible.ReplaceAccessibleSelection(text)
		if replaced {
			return nil
		}
		if err != nil && t.deps.Focus == nil {
			return err
		}
	}
	if t.deps.Focus == nil {
		return ErrReplacementNotAccepted
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	paste := New(Deps{
		Clock: t.deps.Clock, Clipboard: t.deps.Clipboard, SelectedText: t.deps.SelectedText, Paster: t.deps.Paster,
		Focus: t.deps.Focus, RestoreDelay: t.deps.RestoreDelay,
		Source: func() platform.FocusTarget { return platform.FocusTarget{Window: source.Window, PID: source.PID} },
	})
	replaced, err := paste.Replace(text)
	if err == nil && !replaced {
		err = errors.New("the paste was not sent")
	}
	return err
}

// DigestOf is the digest a replacement compares the current selection against, so the text read need not be kept.
func DigestOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}
