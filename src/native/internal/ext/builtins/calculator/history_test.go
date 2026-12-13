package calculator

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// memStorage keeps JSON values in memory, as the host's storage does.
type memStorage struct {
	api.Storage
	values map[string][]byte
}

func (m *memStorage) Get(key string, into any) (bool, error) {
	raw, ok := m.values[key]
	if !ok {
		return false, nil
	}
	return true, json.Unmarshal(raw, into)
}

func (m *memStorage) Set(key string, value any) error {
	raw, err := json.Marshal(value)
	m.values[key] = raw
	return err
}

func (m *memStorage) Delete(key string) error {
	delete(m.values, key)
	return nil
}

// historyContext serves a clock that tests move, storage, and a navigation that records the pushed view.
type historyContext struct {
	fakeContext
	storage *memStorage
	now     *time.Time
	pushed  *api.View
}

func (c historyContext) Storage() api.Storage { return c.storage }
func (c historyContext) Clock() api.Clock     { return fixedClock{now: *c.now} }
func (c historyContext) Navigation() api.Navigation {
	return pushRecorder{pushed: c.pushed}
}

type pushRecorder struct {
	api.Navigation
	pushed *api.View
}

func (p pushRecorder) Push(view *api.View) api.Result {
	*p.pushed = *view
	return api.Result{View: view}
}

func newHistoryContext() (historyContext, *time.Time) {
	now := testNow
	return historyContext{storage: &memStorage{values: map[string][]byte{}}, now: &now, pushed: &api.View{}}, &now
}

// copyAnswer runs the primary action of the row the query answers, as the palette does on Enter.
func copyAnswer(t *testing.T, ctx historyContext, query string) api.Result {
	t.Helper()
	items, err := New(nil, time.UTC).SearchItems(ctx, query)
	if err != nil || len(items) != 1 {
		t.Fatalf("SearchItems(%q) = %v, %v", query, items, err)
	}
	result, err := New(nil, time.UTC).RunAction(ctx, api.Invocation{Ref: *items[0].Primary.Ref})
	if err != nil {
		t.Fatalf("copy %q: %v", query, err)
	}
	return result
}

func TestCopyingAnAnswerRecordsItAndStillCopies(t *testing.T) {
	ctx, now := newHistoryContext()
	result := copyAnswer(t, ctx, "2 + 2")
	if result.Next == nil || result.Next.Kind != api.ActionCopyText || result.Next.Text != "4" {
		t.Fatalf("next = %+v, want a copy of 4", result.Next)
	}
	*now = now.Add(time.Minute)
	copyAnswer(t, ctx, "10 * 3")
	entries := loadHistory(ctx)
	if len(entries) != 2 || entries[0].Display != "30" || entries[1].Display != "4" || entries[1].Query != "2 + 2" {
		t.Fatalf("history = %+v, want 10 * 3 first", entries)
	}
}

func TestPastingAnAnswerRecordsItAndPastes(t *testing.T) {
	ctx, _ := newHistoryContext()
	items, _ := New(nil, time.UTC).SearchItems(ctx, "6 * 7")
	paste := items[0].Actions[len(items[0].Actions)-1]
	result, err := New(nil, time.UTC).RunAction(ctx, api.Invocation{Ref: *paste.Ref})
	if err != nil || result.Next == nil || result.Next.Kind != api.ActionPasteText || result.Next.Text != "42" {
		t.Fatalf("paste = %+v, %v", result.Next, err)
	}
	if entries := loadHistory(ctx); len(entries) != 1 || entries[0].Copy != "42" {
		t.Fatalf("history = %+v", entries)
	}
}

func TestHistoryRepeatsMoveUpAndTheListIsCapped(t *testing.T) {
	ctx, now := newHistoryContext()
	copyAnswer(t, ctx, "1 + 1")
	copyAnswer(t, ctx, "2 + 2")
	*now = now.Add(time.Second)
	copyAnswer(t, ctx, "1 + 1")
	entries := loadHistory(ctx)
	if len(entries) != 2 || entries[0].Query != "1 + 1" {
		t.Fatalf("history = %+v, want the repeat moved to the top", entries)
	}
	for i := 0; i < historyLimit+10; i++ {
		*now = now.Add(time.Second)
		copyAnswer(t, ctx, fmt.Sprintf("1 + 10*%d", i))
	}
	if got := len(loadHistory(ctx)); got != historyLimit {
		t.Fatalf("history holds %d entries, want the cap %d", got, historyLimit)
	}
}

func TestCalculatorHistoryCommandListsNewestFirstWithActions(t *testing.T) {
	ctx, now := newHistoryContext()
	copyAnswer(t, ctx, "2 + 2")
	*now = now.Add(5 * time.Minute)
	copyAnswer(t, ctx, "3 * 3")
	*now = now.Add(2 * time.Hour)
	ext := New(nil, time.UTC)
	commands, _ := ext.Commands(ctx)
	if len(commands) != 1 || commands[0].Title != "Calculator History" {
		t.Fatalf("commands = %+v", commands)
	}
	if _, err := ext.RunAction(ctx, api.Invocation{Ref: api.ActionRef{ID: HistoryCommandID}}); err != nil {
		t.Fatal(err)
	}
	items := ctx.pushed.Items
	if len(items) != 2 || items[0].Title != "3 * 3 = 9" || items[0].Subtitle != "2h ago" || items[1].Subtitle != "2h ago" {
		t.Fatalf("items = %+v", items)
	}
	var titles []string
	for _, action := range items[0].Actions {
		titles = append(titles, action.Title)
	}
	if got := strings.Join(titles, "|"); got != "Paste Result|Continue Calculation|Run Again|Remove from History|Clear History" {
		t.Fatalf("actions = %q", got)
	}
	if items[0].Primary.Kind != api.ActionCopyText || items[0].Primary.Text != "9" {
		t.Fatalf("primary = %+v", items[0].Primary)
	}
	if ctx.pushed.EmptyView == nil || ctx.pushed.Refresh == nil {
		t.Fatal("the history view lacks an empty state or a refresh")
	}
}

func TestRemoveAndClearHistoryPatchTheList(t *testing.T) {
	ctx, now := newHistoryContext()
	copyAnswer(t, ctx, "2 + 2")
	*now = now.Add(time.Second)
	copyAnswer(t, ctx, "3 * 3")
	ext := New(nil, time.UTC)
	first := loadHistory(ctx)[0]
	result, err := ext.RunAction(ctx, api.Invocation{Ref: api.ActionRef{ID: refRemoveHistory, Args: map[string]string{argID: first.ID}}})
	if err != nil || result.Patch == nil || len(result.Patch.Items) != 1 || result.Patch.Items[0].Title != "2 + 2 = 4" {
		t.Fatalf("remove = %+v, %v", result.Patch, err)
	}
	result, err = ext.RunAction(ctx, api.Invocation{Ref: api.ActionRef{ID: refClearHistory}})
	if err != nil || result.Patch == nil || len(result.Patch.Items) != 0 || len(loadHistory(ctx)) != 0 {
		t.Fatalf("clear = %+v, %v", result.Patch, err)
	}
	if _, err := ext.RunAction(ctx, api.Invocation{Ref: api.ActionRef{ID: "nope"}}); !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("unknown action error = %v", err)
	}
}

func TestTypingCalcAloneListsRecentResultsAndAnythingElseDoesNot(t *testing.T) {
	ctx, _ := newHistoryContext()
	copyAnswer(t, ctx, "2 + 2")
	ext := New(nil, time.UTC)
	for _, query := range []string{"calc", "Calculator", " calc "} {
		items, err := ext.SearchItems(ctx, query)
		if err != nil || len(items) != 1 || items[0].Title != "2 + 2 = 4" {
			t.Errorf("SearchItems(%q) = %+v, %v", query, items, err)
		}
	}
	if items, _ := ext.SearchItems(ctx, ""); items != nil {
		t.Errorf("an empty query lists %+v at the root", items)
	}
	empty, _ := newHistoryContext()
	if items, _ := ext.SearchItems(empty, "calc"); len(items) != 0 {
		t.Errorf("empty history lists %+v", items)
	}
}

func TestCopyOfAnEmptyAnswerIsRefused(t *testing.T) {
	ctx, _ := newHistoryContext()
	_, err := New(nil, time.UTC).RunAction(ctx, api.Invocation{Ref: api.ActionRef{ID: refCopy}})
	if !errors.Is(err, api.ErrInvalidInput) {
		t.Fatalf("error = %v", err)
	}
}
