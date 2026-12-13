package calculator

import (
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

// Texts of the history view.
const (
	historyTitle       = "Calculator History"
	historyPlaceholder = "Search calculator history"
	historyEmptyTitle  = "No calculations yet."
	historyEmptyBody   = "Results you copy or paste show up here."
	// rootHistoryRows is how many recent results the root shows when the person types only "calc".
	rootHistoryRows = 8
	// scoreRootHistory ranks a recent result below a live answer.
	scoreRootHistory = 900
)

// Shortcuts of a history row's actions.
const (
	removeShortcut = "CommandOrControl+Backspace"
)

// historyListView is the Calculator History list, newest first.
func historyListView(entries []historyEntry, now time.Time) api.View {
	view := api.ListView(historyTitle, historyItems(entries, now, 0)...)
	view.Placeholder = historyPlaceholder
	view.EmptyView = &api.EmptyState{Title: historyEmptyTitle, Subtitle: historyEmptyBody}
	view.Refresh = &api.Refresh{Ref: &api.ActionRef{ID: refRefreshHistory}}
	return view
}

// historyItems turns entries into rows. A limit above zero keeps only that many.
func historyItems(entries []historyEntry, now time.Time, limit int) []api.Item {
	if limit > 0 && len(entries) > limit {
		entries = entries[:limit]
	}
	items := make([]api.Item, 0, len(entries))
	for _, entry := range entries {
		items = append(items, historyRow(entry, now))
	}
	return items
}

// historyRow is one past result: Enter copies it, and the actions paste it, continue from it, run its question again,
// or remove it.
func historyRow(entry historyEntry, now time.Time) api.Item {
	remove := api.Destructive(api.WithConfirmation(
		api.Run(refRemoveHistory, "Remove from History", map[string]string{argID: entry.ID}),
		api.Confirmation{Title: "Remove “" + entry.Display + "”", Message: "This cannot be undone.", Destructive: true}))
	remove.Shortcut = removeShortcut
	clear := api.Destructive(api.WithConfirmation(
		api.Run(refClearHistory, "Clear History", nil),
		api.Confirmation{Title: "Clear calculator history", Message: "This cannot be undone.", Destructive: true}))
	return api.Item{
		ID: entry.ID, Title: entry.Title, Subtitle: ageText(now, entry.At), Icon: "calculator",
		Section: search.KindCalculator, Score: scoreRootHistory,
		Keywords:   strings.Fields(entry.Query + " " + entry.Display),
		Appearance: &api.Appearance{Foreground: api.ColorOrange},
		Primary:    ptr(api.CopyText("Copy Result", entry.Copy, false)),
		Actions: []api.Action{
			api.PasteText("Paste Result", entry.Copy),
			withShortcut(api.SetQuery("Continue Calculation", entry.Raw), continueShortcut),
			api.SetQuery("Run Again", entry.Query),
			remove, clear,
		},
	}
}
