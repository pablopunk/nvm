package main

import (
	"errors"
	"sort"
	"strings"
	"sync"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// acme.reorder is the dev fixture of reorderable lists: four rows the user drags, or moves with the host's Move
// actions, into another order. The fixture keeps the order and answers with the rows in it. The row "Pinned" refuses
// to move, so the host puts the rows back and shows why.

const pinnedID = "pinned"

var (
	mu    sync.Mutex
	order = []string{"alpha", "beta", pinnedID, "gamma"}
)

// SearchItems offers the fixture's view as a root row for queries that name it, so the palette can open it.
func SearchItems(ctx api.Context, query string) ([]api.Item, error) {
	if !strings.Contains(strings.ToLower("Reorder fixture: order rows"), strings.ToLower(query)) {
		return nil, nil
	}
	return []api.Item{{ID: "open", Title: "Reorder fixture: order rows", Primary: api.Primary(api.Run("open", "Open", nil))}}, nil
}

func Commands(ctx api.Context) ([]api.Command, error) {
	return []api.Command{{ID: "open", Title: "Reorder fixture"}}, nil
}

func RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	switch in.Ref.ID {
	case "open":
		view := orderedView()
		return api.Result{View: &view}, nil
	case "reorder":
		if err := keepOrder(in.ItemIDs, in.SelectedItemID); err != nil {
			return api.Result{}, err
		}
		view := orderedView()
		return api.Result{View: &view, Navigation: api.NavReplace}, nil
	}
	return api.Result{}, errors.New("unknown action " + in.Ref.ID)
}

// keepOrder saves ids as the order, unless the row moved is the pinned one or ids are not the rows.
func keepOrder(ids []string, moved string) error {
	mu.Lock()
	defer mu.Unlock()
	if moved == pinnedID {
		return errors.New("Pinned stays where it is")
	}
	if !sameRows(ids, order) {
		return errors.New("the order must name every row once")
	}
	order = append([]string(nil), ids...)
	return nil
}

// sameRows reports whether a and b name the same rows, each once.
func sameRows(a, b []string) bool {
	x, y := append([]string(nil), a...), append([]string(nil), b...)
	sort.Strings(x)
	sort.Strings(y)
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if x[i] != y[i] || i > 0 && x[i] == x[i-1] {
			return false
		}
	}
	return true
}

func orderedView() api.View {
	mu.Lock()
	defer mu.Unlock()
	items := make([]api.Item, 0, len(order))
	for i, id := range order {
		title := strings.ToUpper(id[:1]) + id[1:]
		items = append(items, api.Item{ID: id, Title: title, Accessories: []api.Accessory{{Text: positionLabel(i)}}})
	}
	view := api.ListView("Reorder Fixture", items...)
	view.OnReorder = &api.ActionRef{ID: "reorder"}
	return view
}

func positionLabel(i int) string {
	labels := []string{"First", "Second", "Third", "Fourth"}
	if i >= len(labels) {
		return ""
	}
	return labels[i]
}
