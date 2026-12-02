package fake

import (
	"context"
	"sync"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// SelectionSources holds the focused field the test sets, the way macOS holds an accessibility element: a hold keeps
// the field it took, so changing the focus later does not change what an earlier hold reads.
//
//	set.SelectionSources.Focus(platform.SelectionSource{AppName: "Editor", PID: 7, LaunchedAt: "1"}, "selected words")
type SelectionSources struct {
	mu      sync.Mutex
	focused *HeldField
	err     error
	holds   []*HeldField
}

var _ platform.SelectionSources = (*SelectionSources)(nil)

// NewSelectionSources returns sources with no focused field.
func NewSelectionSources() *SelectionSources { return &SelectionSources{err: platform.ErrNotFound} }

// Focus makes a new field of source the focused one, holding text as its selection, and returns it.
func (s *SelectionSources) Focus(source platform.SelectionSource, text string) *HeldField {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.focused, s.err = &HeldField{source: source, text: text}, nil
	return s.focused
}

// Fail makes every hold fail with err until Focus.
func (s *SelectionSources) Fail(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.err = err
}

// HoldFocused holds the focused field, or fails as Fail set. Like the macOS helper, it refuses with ErrConflict when
// the focused field's app is not expected.
func (s *SelectionSources) HoldFocused(_ context.Context, expected platform.WindowApp) (platform.HeldSelection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return nil, s.err
	}
	if expected.PID != s.focused.source.PID || expected.BundleID != s.focused.source.AppID {
		return nil, platform.ErrConflict
	}
	hold := &HeldField{field: s.focused, source: s.focused.source}
	s.holds = append(s.holds, hold)
	return hold, nil
}

// Holds returns every hold taken, in order.
func (s *SelectionSources) Holds() []*HeldField {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*HeldField(nil), s.holds...)
}

// FrontApp is the app identity a caller finds in front for source, the one HoldFocused expects.
func FrontApp(source platform.SelectionSource) platform.WindowApp {
	return platform.WindowApp{PID: source.PID, BundleID: source.AppID, Name: source.AppName}
}

// HeldField is a focused field, or a hold of one. Select and Protect act on the field; a hold reads its field.
type HeldField struct {
	mu        sync.Mutex
	busy      sync.Mutex
	field     *HeldField
	source    platform.SelectionSource
	text      string
	protected bool
	stalled   chan struct{}
	reads     int
	released  bool
}

// StallReads makes every read of the field wait, keeping its hold busy the way a stuck app keeps the helper, until
// the returned resume runs.
func (h *HeldField) StallReads() (resume func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	stalled := make(chan struct{})
	h.stalled = stalled
	var once sync.Once
	return func() { once.Do(func() { close(stalled) }) }
}

func (h *HeldField) stall() <-chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.stalled
}

// Select makes text the field's selection.
func (h *HeldField) Select(text string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.text = text
}

// Protect turns the field into a password field.
func (h *HeldField) Protect() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.protected = true
}

func (h *HeldField) Source() platform.SelectionSource { return h.source }

// ReadSelectedText reads the held field's selection, refusing a protected field and a released hold.
func (h *HeldField) ReadSelectedText(context.Context) (string, error) {
	h.busy.Lock()
	defer h.busy.Unlock()
	if !h.countRead() {
		return "", platform.ErrTargetGone
	}
	if stalled := h.field.stall(); stalled != nil {
		<-stalled
	}
	h.field.mu.Lock()
	defer h.field.mu.Unlock()
	if h.field.protected {
		return "", platform.ErrProtectedTarget
	}
	return h.field.text, nil
}

func (h *HeldField) countRead() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.released {
		return false
	}
	h.reads++
	return true
}

// Release waits for a read in flight, as a helper serving one request does, then lets the field go.
func (h *HeldField) Release() {
	h.busy.Lock()
	defer h.busy.Unlock()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.released = true
}

// Reads is how many reads reached the hold before its release.
func (h *HeldField) Reads() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.reads
}

// Released reports whether the hold was released.
func (h *HeldField) Released() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.released
}
