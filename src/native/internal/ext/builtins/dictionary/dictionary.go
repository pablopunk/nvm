// Package dictionary is the Define Word built-in: a list whose search field is the word, whose rows are the word's
// senses (part of speech, definition, example) and its synonyms, and whose Enter copies. Definitions come from the
// free dictionaryapi.dev service through the extension network service and are cached, so a word looked up once
// answers at once afterwards and the typed word never waits on the network. At the root, "define <word>" offers the
// same lookup; the built-in adds no row to the web fallbacks, which echo every query.
//
// Layer: ext. The package imports api, search and the standard library.
package dictionary

import (
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

// ID is the built-in's identity.
const ID = "nevermind.dictionary"

// Title names the command and its view.
const Title = "Define Word"

// CommandID is the command's id.
const CommandID = "define-word"

// Action ids of the built-in's handlers. Define is the root row's and a synonym's action, and carries the word.
const (
	rowsAction   = "rows"
	lookupAction = "lookup"
	defineAction = "define"
	wordArg      = "word"
)

// scoreDefine is the band of the root "define <word>" row, level with the timer's: the user typed the verb.
const scoreDefine = 900

// Extension is the dictionary built-in. It keeps no state: definitions live in the host's extension cache.
type Extension struct{}

// New returns the dictionary built-in.
func New() Extension {
	return Extension{}
}

// Manifest identifies the built-in. It fetches definitions, which the network declaration covers, and copies them,
// which needs the clipboard.
func (Extension) Manifest() api.Manifest {
	return api.Manifest{
		APIVersion:   "1.0",
		Identity:     api.Identity{ID: ID, Title: "Dictionary"},
		Capabilities: []api.Capability{api.CapabilityNetwork, api.CapabilityDesktopClipboard},
	}
}

// Commands lists Define Word, found by a typed query only.
func (Extension) Commands(api.Context) ([]api.Command, error) {
	return []api.Command{{
		ID: CommandID, Title: Title, Subtitle: "Definitions, examples and synonyms", Icon: "book-open",
		Keywords: []string{"dictionary", "define", "definition", "meaning", "synonym", "word"},
		Section:  search.KindCommands, LearnKey: "cmd:" + Title,
		Appearance: &api.Appearance{Foreground: api.ColorPurple}, Placement: []api.Placement{api.PlacementSearch},
	}}, nil
}

// SearchItems offers the lookup of the word of a query such as "define serene". Any other query has no row.
func (Extension) SearchItems(_ api.Context, query string) ([]api.Item, error) {
	word, ok := wordAfterVerb(query)
	if !ok {
		return nil, nil
	}
	open := api.Run(defineAction, "Define", map[string]string{wordArg: word})
	return []api.Item{{
		ID: "define:" + word, Title: "Define " + word, Subtitle: "Look up the meaning", Icon: "book-open",
		Appearance: &api.Appearance{Foreground: api.ColorPurple}, Section: search.KindCommands, Score: scoreDefine,
		Primary: &open,
	}}, nil
}

// wordAfterVerb is the word a query such as "define serene" or "def serene" asks about.
func wordAfterVerb(query string) (string, bool) {
	verb, rest, found := strings.Cut(strings.TrimSpace(query), " ")
	if !found || (!strings.EqualFold(verb, "define") && !strings.EqualFold(verb, "def")) {
		return "", false
	}
	return normalizeWord(rest)
}

// RunAction opens the view, answers its search from the cache, looks a word up after the user pauses, and opens the
// definition of a word a row names.
func (Extension) RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	switch in.Ref.ID {
	case CommandID:
		view := searchView()
		return api.Result{View: &view}, nil
	case rowsAction:
		return api.Result{Patch: &api.ViewPatch{Items: cachedRows(ctx, searchedWord(in))}}, nil
	case lookupAction:
		return lookup(ctx, in.Value), nil
	case defineAction:
		return define(ctx, in.Ref.Args[wordArg]), nil
	}
	return api.Result{}, fmt.Errorf("the dictionary built-in has no action %q: %w", in.Ref.ID, api.ErrInvalidInput)
}

// searchView is the Define Word list. Its search field is the word; the rows of a cached word answer at once, and the
// lookup of any other word fills them in after the user pauses.
func searchView() api.View {
	return api.View{
		Kind: api.ViewList, Title: Title, Placeholder: "Type a word",
		EmptyView:      &api.EmptyState{Title: "Type a word", Subtitle: "Definitions, examples and synonyms appear here."},
		Search:         &api.ActionRef{ID: rowsAction},
		OnSearchChange: &api.ActionRef{ID: lookupAction},
	}
}

// searchedWord is the word a search asks about: the typed text, or, while the field is empty, the word the view was
// opened for.
func searchedWord(in api.Invocation) string {
	if strings.TrimSpace(in.Value) != "" {
		return in.Value
	}
	return in.Ref.Args[wordArg]
}

// wordView is the list of one word's rows, opened from the root row or a synonym. The host answers a searchable list
// from its search action, so the word rides on that action and answers the empty field; typing looks up another word.
func wordView(word string, empty api.EmptyState) api.View {
	view := searchView()
	view.Title = Title + ": " + word
	view.Search = &api.ActionRef{ID: rowsAction, Args: map[string]string{wordArg: word}}
	view.EmptyView = &empty
	return view
}

// cachedRows are the rows of a word already looked up, or none: the search never waits on the network.
func cachedRows(ctx api.Context, text string) []api.Item {
	word, ok := normalizeWord(text)
	if !ok {
		return nil
	}
	if found, hit := cachedEntry(ctx, word); hit {
		return rowsOf(word, found)
	}
	return nil
}

// lookup fetches a word that is not cached yet and answers its rows as the second batch of the search. A word that
// was cached has its rows already, so the batch is empty.
func lookup(ctx api.Context, text string) api.Result {
	word, ok := normalizeWord(text)
	if !ok {
		return api.Result{Patch: &api.ViewPatch{}}
	}
	if _, hit := cachedEntry(ctx, word); hit {
		return api.Result{Patch: &api.ViewPatch{}}
	}
	found, state := fetchEntry(ctx, word)
	if state != lookupFound {
		empty := emptyFor(state, word)
		return api.Result{Patch: &api.ViewPatch{EmptyView: &empty}}
	}
	return api.Result{Patch: &api.ViewPatch{SearchItems: rowsOf(word, found)}}
}

// define opens the rows of a word. The user asked for it with Enter, so the lookup runs inside the action.
func define(ctx api.Context, text string) api.Result {
	word, ok := normalizeWord(text)
	if !ok {
		return api.Result{}
	}
	_, state := entryFor(ctx, word)
	view := wordView(word, emptyFor(state, word))
	return api.Result{View: &view}
}

// entryFor is the cached entry of a word, or the fetched one.
func entryFor(ctx api.Context, word string) (entry, lookupState) {
	if found, hit := cachedEntry(ctx, word); hit {
		return found, lookupFound
	}
	return fetchEntry(ctx, word)
}

// emptyFor is the empty state that says why a word has no rows.
func emptyFor(state lookupState, word string) api.EmptyState {
	if state == lookupUnreachable {
		return api.EmptyState{Title: "Dictionary unavailable", Subtitle: "Check your connection and try again."}
	}
	return api.EmptyState{Title: "No definition for " + word, Subtitle: "Check the spelling or try another word."}
}
