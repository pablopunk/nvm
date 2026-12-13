// Package calculator is the built-in that answers calculator queries in the root and the palette: arithmetic,
// percentages, units, calendar and clock questions, and currency conversions priced from the cached exchange rates.
// Its answer row says the query is answered, so the web and Automate fallbacks step aside.
//
// Layer: ext. The package imports api, calc, safego, logx, search and the standard library.
//
// It also keeps the recent results the person copied or pasted, and lists them as Calculator History.
package calculator

import (
	"fmt"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/features/calc"
	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/search"
)

// ID is the built-in's identity.
const ID = "nevermind.calculator"

// Extension is the calculator built-in. Its quotes live in the cache it was given, so currency answers survive a
// restart; a nil cache keeps them in memory only.
type Extension struct {
	base *calc.Calculator
	rate *calc.RateService
}

// New returns the calculator built-in over cache, the store the exchange rates are kept in. zone is where calendar
// answers are computed; nil means the machine's zone.
func New(cache calc.RateCache, zone *time.Location) Extension {
	rates, err := calc.NewRateService(cache)
	if err != nil {
		logx.Default().Warn("calculator rates could not be loaded", logx.F{"error": err.Error()})
	}
	return Extension{base: calc.New(nil, zone, rates), rate: rates}
}

// Manifest identifies the built-in. It declares the network capability because it fetches exchange rates.
func (Extension) Manifest() api.Manifest {
	return api.Manifest{
		APIVersion:   "1.0",
		Identity:     api.Identity{ID: ID, Title: "Calculator"},
		Capabilities: []api.Capability{api.CapabilityNetwork, api.CapabilityDesktopClipboard, api.CapabilityDesktopKeyboard},
	}
}

// SearchItems answers the query with the calculator's result row, or with none. The time is the one the call's
// context serves.
func (e Extension) SearchItems(ctx api.Context, query string) ([]api.Item, error) {
	if query == "" {
		return nil, nil
	}
	if isHistoryTrigger(query) {
		return historyItems(loadHistory(ctx), ctx.Clock().Now(), rootHistoryRows), nil
	}
	engine := e.base.WithClock(ctx.Clock())
	r, ok := engine.Query(query)
	if !ok {
		e.refreshRatesSoon(ctx, query, nil)
		return nil, nil
	}
	if r.Kind == calc.KindRate {
		e.refreshRatesSoon(ctx, query, &r)
	}
	return []api.Item{resultItem(r)}, nil
}

// isHistoryTrigger reports whether a query is only the word that opens the calculator, which lists recent results.
func isHistoryTrigger(query string) bool {
	switch strings.ToLower(strings.TrimSpace(query)) {
	case "calc", "calculator":
		return true
	}
	return false
}

// Commands lists Calculator History, found by its name and the words people use for it.
func (Extension) Commands(api.Context) ([]api.Command, error) {
	return []api.Command{{
		ID: HistoryCommandID, Title: historyTitle, Subtitle: "Recent results you copied or pasted", Icon: "calculator",
		Keywords: []string{"calculator", "calc", "history", "recent", "results"}, Appearance: &api.Appearance{Foreground: api.ColorOrange},
		Section: search.KindCommands, LearnKey: "cmd:" + historyTitle,
	}}, nil
}

// RunAction opens the history, and records the answer a row's copy or paste carries before it copies or pastes.
func (e Extension) RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	args := in.Ref.Args
	switch in.Ref.ID {
	case HistoryCommandID:
		view := historyListView(loadHistory(ctx), ctx.Clock().Now())
		return ctx.Navigation().Push(&view), nil
	case refCopy, refPaste:
		return e.recordAndRun(ctx, in.Ref.ID, args)
	case refRemoveHistory:
		if err := removeHistory(ctx, args[argID]); err != nil {
			return api.Result{}, err
		}
		return historyPatch(ctx), nil
	case refClearHistory:
		if err := clearHistory(ctx); err != nil {
			return api.Result{}, err
		}
		return historyPatch(ctx), nil
	case refRefreshHistory:
		return historyPatch(ctx), nil
	}
	return api.Result{}, fmt.Errorf("the calculator has no action %q: %w", in.Ref.ID, api.ErrInvalidInput)
}

// recordAndRun saves the answer in the history, then hands the host the copy or paste. A history that cannot be written
// never stops the copy.
func (Extension) recordAndRun(ctx api.Context, ref string, args map[string]string) (api.Result, error) {
	entry := entryFromArgs(args)
	if entry.Copy == "" {
		return api.Result{}, fmt.Errorf("the answer to copy is empty: %w", api.ErrInvalidInput)
	}
	if err := recordHistory(ctx, entry); err != nil {
		logx.Default().Warn("calculator history", logx.F{"error": err.Error()})
	}
	next := api.CopyText("Copy Result", entry.Copy, false)
	if ref == refPaste {
		next = api.PasteText("Paste Result", entry.Copy)
	}
	return api.Result{Next: &next}, nil
}

// historyPatch replaces the history list's rows with the saved results.
func historyPatch(ctx api.Context) api.Result {
	return api.Result{Patch: &api.ViewPatch{Mode: api.PatchReplace, Items: historyItems(loadHistory(ctx), ctx.Clock().Now(), 0)}}
}

var (
	_ api.SearchProvider  = Extension{}
	_ api.CommandProvider = Extension{}
	_ api.ActionHandler   = Extension{}
)
