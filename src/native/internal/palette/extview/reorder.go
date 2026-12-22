package extview

import (
	"slices"
	"strconv"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

// reorderSection is the action menu group of the host's Move actions.
const reorderSection = "Order"

// reorderable reports whether the user may move the view's rows: the view names OnReorder, holds its items as one plain
// list, and none of them drags files out, which would take the row's drag.
func (s *Session) reorderable() bool {
	v := s.view
	if v.OnReorder == nil || v.Kind != api.ViewList || len(s.sections) != 0 || v.Source != nil || v.Search != nil || v.Pagination != nil {
		return false
	}
	for _, item := range s.items {
		if len(api.DragPaths(item)) > 0 {
			return false
		}
	}
	return true
}

// reorderHook is what the palette calls when the user drops dragged rows, or nil when the view cannot be reordered.
func (s *Session) reorderHook() func(order []string, moved string) {
	if !s.reorderable() {
		return nil
	}
	return s.reorderShown
}

// reorderShown puts the shown rows in order. The rows shown are the items this system supports; any other item keeps
// its place among them.
func (s *Session) reorderShown(order []string, moved string) {
	if items, ok := itemsWithShownOrder(s.items, s.shownItemIDs(), order); ok {
		s.reorderTo(items, moved)
	}
}

// shownItemIDs are the ids of the items the list shows, in their order: those this system supports.
func (s *Session) shownItemIDs() []string {
	var ids []string
	for _, item := range s.items {
		if itemSupported(s.deps, item) {
			ids = append(ids, item.ID)
		}
	}
	return ids
}

// itemsWithShownOrder returns items with the shown ones in order, each hidden item left where it was. It is false when
// order does not name exactly the shown items.
func itemsWithShownOrder(items []api.Item, shown, order []string) ([]api.Item, bool) {
	if len(order) != len(shown) || !sameIDs(shown, order) {
		return nil, false
	}
	byID := make(map[string]api.Item, len(items))
	isShown := make(map[string]bool, len(shown))
	for _, item := range items {
		byID[item.ID] = item
	}
	for _, id := range shown {
		isShown[id] = true
	}
	out := make([]api.Item, 0, len(items))
	next := 0
	for _, item := range items {
		if !isShown[item.ID] {
			out = append(out, item)
			continue
		}
		out = append(out, byID[order[next]])
		next++
	}
	return out, true
}

func sameIDs(a, b []string) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y) && len(slices.Compact(x)) == len(a)
}

// reorderTo shows items at once, keeps the choice on moved, and asks the extension to keep the order. One move runs at a
// time; a move made while another is saved is dropped. The extension's answer replaces the rows; a failure puts the
// rows back where they were and says why.
func (s *Session) reorderTo(items []api.Item, moved string) {
	invoke := s.deps.userActionInvoker()
	if s.reordering || invoke == nil || !s.reorderable() {
		return
	}
	previous := s.items
	s.items, s.selectID, s.reordering = items, moved, true
	s.refreshHost()
	ids := make([]string, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	in := api.Invocation{Ref: *s.view.OnReorder, ItemIDs: ids, SelectedItemID: moved, Installation: s.installationIdentity}
	invoke(s.extID, in, func(result api.Result, failure *api.Failure) {
		s.reordering = false
		if failure != nil {
			s.items, s.selectID = previous, moved
			s.toast(failure.Message)
			s.refreshHost()
			return
		}
		s.selectID = moved
		s.applyInPlace(result)
	})
}

// moveActions are the host's Move Up, Move Down and Move to Top on the row of item, the keyboard's way to reorder. They
// have no shortcut of their own; the user binds one. An action that cannot move the row is shown disabled.
func (s *Session) moveActions(item api.Item) []search.Action {
	if !s.reorderable() || !itemSupported(s.deps, item) {
		return nil
	}
	shown := s.shownItemIDs()
	at := slices.Index(shown, item.ID)
	moves := []struct {
		title, disabled string
		to              int
		cannot          bool
	}{
		{"Move Up", "Already first", at - 1, at == 0},
		{"Move Down", "Already last", at + 2, at == len(shown)-1},
		{"Move to Top", "Already first", 0, at == 0},
	}
	out := make([]search.Action, 0, len(moves))
	for _, move := range moves {
		action := search.Action{Title: move.title, Section: reorderSection, MenuOnly: true, Payload: item.ID + "@" + strconv.Itoa(at)}
		if move.cannot {
			action.Disabled = move.disabled
		} else {
			to := move.to
			action.Run = func(search.Host) { s.moveShown(item.ID, to) }
		}
		out = append(out, action)
	}
	return out
}

// moveShown moves the shown row id before the shown row at index to, len for the end.
func (s *Session) moveShown(id string, to int) {
	shown := s.shownItemIDs()
	from := slices.Index(shown, id)
	if from < 0 {
		return
	}
	order := moveIDs(shown, from, min(max(to, 0), len(shown)))
	s.reorderShown(order, id)
}

// moveIDs returns ids with the one at from moved before the one at to, len(ids) for the end.
func moveIDs(ids []string, from, to int) []string {
	out := make([]string, 0, len(ids))
	for i, id := range ids {
		if i == to {
			out = append(out, ids[from])
		}
		if i != from {
			out = append(out, id)
		}
	}
	if to == len(ids) {
		out = append(out, ids[from])
	}
	return out
}
