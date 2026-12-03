package palette

import (
	"reflect"

	"github.com/pablopunk/nvm/native/internal/search"
)

// sameRowsAndActions reports whether rows are the shown rows again, in the same order and with the same actions, so a
// refresh that only changes what the rows say keeps the choice and the open action menu. Rows without an id have no
// identity to keep.
func sameRowsAndActions(shown, rows []search.Item) bool {
	if len(shown) != len(rows) {
		return false
	}
	for i, row := range rows {
		if !sameRowIdentity(shown[i], row) || !sameActions(shown[i].Actions, row.Actions) {
			return false
		}
	}
	return true
}

// republishesRows reports whether rows repeat the shown rows and their actions in the same order, under any publication
// stamps: a provider that answered again with the same rows. Enter keeps the row the user saw across it.
func republishesRows(shown, rows []search.Item) bool {
	if len(shown) != len(rows) {
		return false
	}
	for i, row := range rows {
		again := shown[i]
		again.Publication = row.Publication
		if !sameRowIdentity(again, row) || !sameActions(shown[i].Actions, row.Actions) {
			return false
		}
	}
	return true
}

func sameRowIdentity(a, b search.Item) bool {
	return a.ID != "" && a.ID == b.ID && a.Kind == b.Kind && a.Provider == b.Provider && a.Source == b.Source &&
		a.Publication == b.Publication && a.Disabled == b.Disabled
}

func sameActions(a, b []search.Action) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !sameActionShape(a[i], b[i]) {
			return false
		}
	}
	return true
}

// sameActionShape compares what the menu shows of an action and how it runs, but not its handler, which a refresh
// always builds again.
func sameActionShape(a, b search.Action) bool {
	a.Run, b.Run = nil, nil
	return reflect.DeepEqual(a, b)
}
