// Package widgetstrip keeps the cards extensions draw under the root search field: which extensions the user shows,
// in what order, and the last good cards of each.
package widgetstrip

import (
	"slices"
	"sync"

	"github.com/pablopunk/nvm/native/internal/store"
)

// layoutFile is the store document of the user's widget choices. An extension's widgets show until the user hides
// them, and an extension the order does not name comes after those it does.
const layoutFile = "widgets.json"

type layoutDocument struct {
	Hidden map[string]bool `json:"hidden,omitempty"`
	Order  []string        `json:"order,omitempty"`
}

// Layout is which extensions show widgets and in what order. It is read off the UI thread, so it has a lock.
type Layout struct {
	mu     sync.Mutex
	doc    *store.Collection[layoutDocument]
	hidden map[string]bool
	order  []string
}

// OpenLayout restores the stored choices. With no store, or one that fails to load, the choices last for the run.
func OpenLayout(st *store.Store) *Layout {
	l := &Layout{hidden: map[string]bool{}}
	if st == nil {
		return l
	}
	l.doc = store.Doc(st, layoutFile, 1, func() layoutDocument { return layoutDocument{} })
	if stored, err := l.doc.Load(); err == nil {
		for id, hidden := range stored.Hidden {
			l.hidden[id] = hidden
		}
		l.order = slices.Clone(stored.Order)
	}
	return l
}

// Shown reports whether extension id's widgets show.
func (l *Layout) Shown(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return !l.hidden[id]
}

// SetShown shows or hides extension id's widgets and stores the choice.
func (l *Layout) SetShown(id string, shown bool) {
	l.mu.Lock()
	l.hidden[id] = !shown
	l.mu.Unlock()
	l.save()
}

// Arrange is ids in the user's order: the ones the order names first, then the rest as given.
func (l *Layout) Arrange(ids []string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	arranged := make([]string, 0, len(ids))
	for _, id := range l.order {
		if slices.Contains(ids, id) {
			arranged = append(arranged, id)
		}
	}
	for _, id := range ids {
		if !slices.Contains(arranged, id) {
			arranged = append(arranged, id)
		}
	}
	return arranged
}

// PutFirst puts ids first, in that order, ahead of every other extension, and stores the order.
func (l *Layout) PutFirst(ids []string) {
	l.mu.Lock()
	order := slices.Clone(ids)
	for _, id := range l.order {
		if !slices.Contains(order, id) {
			order = append(order, id)
		}
	}
	l.order = order
	l.mu.Unlock()
	l.save()
}

// Move moves extension id by delta places among all, the extensions that have widgets, and stores the order. A move
// past either end does nothing.
func (l *Layout) Move(id string, all []string, delta int) bool {
	arranged := l.Arrange(all)
	from := slices.Index(arranged, id)
	to := from + delta
	if from < 0 || to < 0 || to >= len(arranged) {
		return false
	}
	arranged[from], arranged[to] = arranged[to], arranged[from]
	l.PutFirst(arranged)
	return true
}

func (l *Layout) save() {
	if l.doc == nil {
		return
	}
	l.mu.Lock()
	snapshot := layoutDocument{Hidden: map[string]bool{}, Order: slices.Clone(l.order)}
	for id, hidden := range l.hidden {
		if hidden {
			snapshot.Hidden[id] = true
		}
	}
	l.mu.Unlock()
	_ = l.doc.Update(func(doc *layoutDocument) { *doc = snapshot })
}
