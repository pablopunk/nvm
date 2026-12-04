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

// republishesRows reports whether rows repeat the shown rows in the same order with actions that do the same, under any
// publication stamps: a provider that answered again with the same rows, which keeps the rows version.
func republishesRows(shown, rows []search.Item) bool {
	if len(shown) != len(rows) {
		return false
	}
	for i, row := range rows {
		again := shown[i]
		again.Publication = row.Publication
		if !sameRowIdentity(again, row) || !sameDescribedActions(shown[i].Actions, row.Actions) {
			return false
		}
	}
	return true
}

// sameDescribedActions reports whether b's actions do what a's did. Only an action whose Payload describes what Run acts
// on can be compared, since a refreshed Run closure may act on new text under the same title.
func sameDescribedActions(a, b []search.Action) bool {
	if !sameActions(a, b) {
		return false
	}
	for _, action := range a {
		if action.Payload == "" {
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
