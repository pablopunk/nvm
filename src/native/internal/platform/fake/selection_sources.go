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

// HoldFocused holds the focused field, or fails as Fail set.
func (s *SelectionSources) HoldFocused(context.Context) (platform.HeldSelection, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return nil, s.err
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

// HeldField is a focused field, or a hold of one. Select and Protect act on the field; a hold reads its field.
type HeldField struct {
	mu        sync.Mutex
	field     *HeldField
	source    platform.SelectionSource
	text      string
	protected bool
	reads     int
	released  bool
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
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.released {
		return "", platform.ErrTargetGone
	}
	h.reads++
	h.field.mu.Lock()
	defer h.field.mu.Unlock()
	if h.field.protected {
		return "", platform.ErrProtectedTarget
	}
	return h.field.text, nil
}

func (h *HeldField) Release() {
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
