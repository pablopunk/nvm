package app

import (
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/supervisor"
	"github.com/pablopunk/nvm/native/internal/search"
)

// reorderFixture is the dev fixture of reorderable lists (internal/ext/testdata/extensions/acme.reorder).
const reorderFixture = "acme.reorder"

func reorderRowTitles(rows []search.Item) []string {
	titles := make([]string, 0, len(rows))
	for _, row := range rows {
		titles = append(titles, row.Title)
	}
	return titles
}

// reorderAction finds the host's action called title on the row of id.
func reorderAction(t *testing.T, rows []search.Item, id, title string) search.Action {
	t.Helper()
	for _, row := range rows {
		if row.ID != id {
			continue
		}
		for _, action := range row.Actions {
			if action.Title == title {
				return action
			}
		}
	}
	t.Fatalf("row %q has no %q action", id, title)
	return search.Action{}
}

func TestTheReorderFixtureKeepsTheOrderTheUserDraggedAndMoved(t *testing.T) {
	m := newFixtureManager(t, reorderFixture)
	waitForState(t, m, reorderFixture, supervisor.StateRunning)
	host := &viewHost{}
	page := fixtureSession(t, m, reorderFixture, "open", syncViewDeps(m)).Open(host)
	if page.Reorder == nil {
		t.Fatal("the fixture's list is not reorderable")
	}
	page.Reorder([]string{"gamma", "alpha", "beta", "pinned"}, "gamma")
	if got := reorderRowTitles(page.Search("")); !slices.Equal(got, []string{"Gamma", "Alpha", "Beta", "Pinned"}) {
		t.Fatalf("rows after a drag = %v", got)
	}
	reorderAction(t, page.Search(""), "beta", "Move to Top").Run(host)
	if got := reorderRowTitles(page.Search("")); !slices.Equal(got, []string{"Beta", "Gamma", "Alpha", "Pinned"}) {
		t.Fatalf("rows after Move to Top = %v", got)
	}
	if up := reorderAction(t, page.Search(""), "beta", "Move Up"); up.Disabled == "" {
		t.Fatal("Move Up on the first row is not disabled")
	}
}

func TestTheReorderFixturePutsTheRowsBackWhenTheMoveIsRefused(t *testing.T) {
	m := newFixtureManager(t, reorderFixture)
	waitForState(t, m, reorderFixture, supervisor.StateRunning)
	host := &viewHost{}
	page := fixtureSession(t, m, reorderFixture, "open", syncViewDeps(m)).Open(host)
	reorderAction(t, page.Search(""), "pinned", "Move Down").Run(host)
	if got := reorderRowTitles(page.Search("")); !slices.Equal(got, []string{"Alpha", "Beta", "Pinned", "Gamma"}) {
		t.Fatalf("rows after a refused move = %v, want them back where they were", got)
	}
	if len(host.toasts) != 1 {
		t.Fatalf("toasts = %v, want the extension's reason", host.toasts)
	}
}
