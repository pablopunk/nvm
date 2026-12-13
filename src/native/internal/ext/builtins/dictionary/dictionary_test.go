package dictionary

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// fakeNetwork answers every fetch with one response and records the addresses it was asked for.
type fakeNetwork struct {
	status int
	body   string
	err    error
	urls   *[]string
}

func (n fakeNetwork) Download(api.DownloadRequest) (api.DownloadResponse, error) {
	return api.DownloadResponse{}, nil
}

func (n fakeNetwork) Fetch(request api.FetchRequest) (api.FetchResponse, error) {
	*n.urls = append(*n.urls, request.URL)
	return api.FetchResponse{Status: n.status, Body: n.body}, n.err
}

// fakeCache is a cache that never expires on its own; expire marks a key stale, as a passed TTL would.
type fakeCache struct {
	fresh map[string]any
	stale map[string]any
}

func newCache() *fakeCache { return &fakeCache{fresh: map[string]any{}, stale: map[string]any{}} }

func (c *fakeCache) Get(key string) (any, bool)   { v, ok := c.fresh[key]; return v, ok }
func (c *fakeCache) Stale(key string) (any, bool) { v, ok := c.stale[key]; return v, ok }
func (c *fakeCache) Has(key string) bool          { _, ok := c.fresh[key]; return ok }
func (c *fakeCache) Invalidate(string)            {}
func (c *fakeCache) Set(key string, value any, _ time.Duration) {
	c.fresh[key], c.stale[key] = value, value
}
func (c *fakeCache) expire() { c.fresh = map[string]any{} }

// fakeContext serves the cache and the network; every other service is absent.
type fakeContext struct {
	api.Context
	cache   *fakeCache
	network api.Network
}

func (c fakeContext) Std() context.Context { return context.Background() }
func (c fakeContext) Cache() api.Cache     { return c.cache }
func (c fakeContext) Network() api.Network { return c.network }

func fixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func serving(t *testing.T, status int, name string) (fakeContext, *[]string) {
	t.Helper()
	urls := new([]string)
	return fakeContext{cache: newCache(), network: fakeNetwork{status: status, body: fixture(t, name), urls: urls}}, urls
}

func run(t *testing.T, ctx api.Context, id string, value string, args map[string]string) api.Result {
	t.Helper()
	result, err := Extension{}.RunAction(ctx, api.Invocation{Ref: api.ActionRef{ID: id, Args: args}, Value: value})
	if err != nil {
		t.Fatalf("%s: %v", id, err)
	}
	return result
}

func titles(items []api.Item) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.Title
	}
	return out
}

func TestLookupListsSensesThenSynonymsAndEnterCopies(t *testing.T) {
	ctx, urls := serving(t, 200, "serene.json")
	result := run(t, ctx, lookupAction, "  Serene ", nil)
	items := result.Patch.SearchItems
	want := "Calm, peaceful, untroubled.|Clear and bright; unclouded.|A clear, calm expanse.|To make calm.|calm|placid|tranquil"
	if got := strings.Join(titles(items), "|"); got != want {
		t.Fatalf("rows = %q, want %q", got, want)
	}
	if len(*urls) != 1 || (*urls)[0] != endpoint+"serene" {
		t.Fatalf("fetched %v, want one lookup of serene", *urls)
	}
	first := items[0]
	if first.Subtitle != "“a serene smile”" || first.Accessories[0].Text != "adjective" {
		t.Fatalf("sense row = %+v, want the example subtitle and part of speech", first)
	}
	if first.Primary.Kind != api.ActionCopyText || first.Primary.Text != "serene (adjective): Calm, peaceful, untroubled." {
		t.Fatalf("primary = %+v, want a copy of the definition", first.Primary)
	}
	synonym := items[4]
	if synonym.Primary.Text != "calm" || synonym.Subtitle != "Synonym of serene" || len(synonym.Actions) != 1 {
		t.Fatalf("synonym row = %+v, want a copy of calm with a define action", synonym)
	}
}

func TestSearchAnswersFromTheCacheAndNeverFetches(t *testing.T) {
	ctx, urls := serving(t, 200, "serene.json")
	if rows := run(t, ctx, rowsAction, "serene", nil).Patch.Items; len(rows) != 0 {
		t.Fatalf("rows before any lookup = %v, want none", titles(rows))
	}
	run(t, ctx, lookupAction, "serene", nil)
	if rows := run(t, ctx, rowsAction, "serene", nil).Patch.Items; len(rows) != 7 {
		t.Fatalf("cached rows = %d, want 7", len(rows))
	}
	again := run(t, ctx, lookupAction, "serene", nil)
	if len(again.Patch.SearchItems) != 0 || len(*urls) != 1 {
		t.Fatalf("second lookup fetched again: urls %v", *urls)
	}
}

func TestUnknownWordIsRememberedAndExplained(t *testing.T) {
	ctx, urls := serving(t, 404, "not_found.json")
	result := run(t, ctx, lookupAction, "qzxv", nil)
	if len(result.Patch.SearchItems) != 0 || result.Patch.EmptyView == nil || !strings.Contains(result.Patch.EmptyView.Title, "qzxv") {
		t.Fatalf("patch = %+v, want an empty state naming the word", result.Patch)
	}
	run(t, ctx, lookupAction, "qzxv", nil)
	if len(*urls) != 1 {
		t.Fatalf("a missing word was asked %d times, want once", len(*urls))
	}
}

func TestNetworkFailureFallsBackToTheStaleCopy(t *testing.T) {
	ctx, urls := serving(t, 200, "serene.json")
	run(t, ctx, lookupAction, "serene", nil)
	ctx.cache.expire()
	ctx.network = fakeNetwork{err: errors.New("offline"), urls: urls}
	if got := run(t, ctx, lookupAction, "serene", nil).Patch.SearchItems; len(got) != 7 {
		t.Fatalf("offline lookup rows = %d, want the stale 7", len(got))
	}
	offline := fakeContext{cache: newCache(), network: fakeNetwork{err: errors.New("offline"), urls: urls}}
	empty := run(t, offline, lookupAction, "other", nil).Patch.EmptyView
	if empty == nil || empty.Title != "Dictionary unavailable" {
		t.Fatalf("empty = %+v, want the unavailable state", empty)
	}
}

func TestRootRowOffersOnlyTheDefineVerb(t *testing.T) {
	rows, _ := Extension{}.SearchItems(nil, "Define serene")
	if len(rows) != 1 || rows[0].Title != "Define serene" || rows[0].QueryFallback || rows[0].Primary.Ref.Args[wordArg] != "serene" {
		t.Fatalf("rows = %+v, want one define row that is not a fallback", rows)
	}
	for _, query := range []string{"serene", "define", "define ", "define a1", "def"} {
		if rows, _ := (Extension{}).SearchItems(nil, query); len(rows) != 0 {
			t.Fatalf("%q produced rows %v", query, titles(rows))
		}
	}
}

func TestDefineActionOpensTheWordsRows(t *testing.T) {
	ctx, _ := serving(t, 200, "serene.json")
	view := run(t, ctx, defineAction, "", map[string]string{wordArg: "serene"}).View
	if view == nil || view.Title != "Define Word: serene" || view.Search == nil {
		t.Fatalf("view = %+v, want a searchable list of serene", view)
	}
	// The host answers a searchable list from its search action, first with the empty field.
	rows := run(t, ctx, view.Search.ID, "", view.Search.Args).Patch.Items
	if len(rows) != 7 {
		t.Fatalf("empty search of the word view = %d rows, want serene's seven", len(rows))
	}
	if typed := run(t, ctx, view.Search.ID, "qzxv", view.Search.Args).Patch.Items; len(typed) != 0 {
		t.Fatalf("typing another word kept serene's rows: %d", len(typed))
	}
}

func TestManifestAndCommandValidate(t *testing.T) {
	ext := New()
	if err := ext.Manifest().ValidateBuiltIn(); err != nil {
		t.Fatal(err)
	}
	commands, _ := ext.Commands(nil)
	for _, command := range commands {
		if err := command.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	view := searchView()
	if err := view.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := ext.RunAction(nil, api.Invocation{Ref: api.ActionRef{ID: "nope"}}); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("unknown action error = %v", err)
	}
}
