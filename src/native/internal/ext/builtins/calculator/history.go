package calculator

import (
	"strconv"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// historyKey is where the recent results are kept in the extension's storage, and historyLimit how many it keeps.
const (
	historyKey   = "history"
	historyLimit = 50
)

// historyEntry is one result the person copied or pasted: what they typed, the answer's texts, and when.
type historyEntry struct {
	ID      string    `json:"id"`
	Query   string    `json:"query"`
	Title   string    `json:"title"`
	Display string    `json:"display"`
	Copy    string    `json:"copy"`
	Raw     string    `json:"raw"`
	Kind    string    `json:"kind"`
	At      time.Time `json:"at"`
}

// loadHistory reads the saved results, newest first. A read that fails is an empty history, not an error: the history
// is a convenience and never blocks the calculator.
func loadHistory(ctx api.Context) []historyEntry {
	var entries []historyEntry
	if found, err := ctx.Storage().Get(historyKey, &entries); err != nil || !found {
		return nil
	}
	return entries
}

// recordHistory puts an entry first. An earlier entry for the same question and answer moves up instead of repeating,
// and the oldest entries past the limit are dropped.
func recordHistory(ctx api.Context, entry historyEntry) error {
	entry.At = ctx.Clock().Now()
	entry.ID = strconv.FormatInt(entry.At.UnixNano(), 36)
	kept := []historyEntry{entry}
	for _, earlier := range loadHistory(ctx) {
		if earlier.Query == entry.Query && earlier.Display == entry.Display {
			continue
		}
		kept = append(kept, earlier)
	}
	if len(kept) > historyLimit {
		kept = kept[:historyLimit]
	}
	return ctx.Storage().Set(historyKey, kept)
}

// removeHistory drops one entry by id.
func removeHistory(ctx api.Context, id string) error {
	var kept []historyEntry
	for _, entry := range loadHistory(ctx) {
		if entry.ID != id {
			kept = append(kept, entry)
		}
	}
	return ctx.Storage().Set(historyKey, kept)
}

// clearHistory forgets every entry.
func clearHistory(ctx api.Context) error {
	return ctx.Storage().Delete(historyKey)
}

// Argument names of the actions that carry an answer.
const (
	argQuery   = "query"
	argTitle   = "title"
	argDisplay = "display"
	argCopy    = "copy"
	argRaw     = "raw"
	argKind    = "kind"
	argID      = "id"
)

// answerArgs is what a row's copy and paste actions carry so the run can record the answer.
func answerArgs(entry historyEntry) map[string]string {
	return map[string]string{
		argQuery: entry.Query, argTitle: entry.Title, argDisplay: entry.Display,
		argCopy: entry.Copy, argRaw: entry.Raw, argKind: entry.Kind,
	}
}

// entryFromArgs rebuilds the answer an action carried.
func entryFromArgs(args map[string]string) historyEntry {
	return historyEntry{
		Query: args[argQuery], Title: args[argTitle], Display: args[argDisplay],
		Copy: args[argCopy], Raw: args[argRaw], Kind: args[argKind],
	}
}

// ageText says how long ago an entry was made.
func ageText(now, at time.Time) string {
	age := now.Sub(at)
	switch {
	case age < time.Minute:
		return "just now"
	case age < time.Hour:
		return strconv.Itoa(int(age/time.Minute)) + "m ago"
	case age < 48*time.Hour:
		return strconv.Itoa(int(age/time.Hour)) + "h ago"
	}
	return strconv.Itoa(int(age/(24*time.Hour))) + "d ago"
}
