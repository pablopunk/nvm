package extview

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

func reorderableView(items ...api.Item) api.View {
	view := listItems(items...)
	view.OnReorder = &api.ActionRef{ID: "reorder"}
	return view
}

func TestAReorderSendsEveryItemInTheNewOrderAndShowsItAtOnce(t *testing.T) {
	var sent []string
	deps := Deps{Invoke: func(_ string, in api.Invocation, done func(api.Result, *api.Failure)) {
		sent = in.ItemIDs
		done(api.Result{}, nil)
	}, Files: fake.NewFS()}
	page := NewSession(deps, "acme", reorderableView(api.Item{ID: "a", Title: "A"}, api.Item{ID: "b", Title: "B"}, api.Item{ID: "c", Title: "C"})).Open(&fakeHost{})
	page.Reorder([]string{"c", "a", "b"}, "c")
	if !slices.Equal(sent, []string{"c", "a", "b"}) {
		t.Fatalf("sent %v", sent)
	}
	if got := rowTitles(page.Search("")); !slices.Equal(got, []string{"C", "A", "B"}) {
		t.Fatalf("rows %v", got)
	}
}

func TestAHiddenItemKeepsItsPlaceWhenTheShownOnesMove(t *testing.T) {
	var sent []string
	deps := Deps{Invoke: func(_ string, in api.Invocation, done func(api.Result, *api.Failure)) {
		sent = in.ItemIDs
		done(api.Result{}, nil)
	}, Files: fake.NewFS(), OperationsSupported: func(ops []api.Operation) bool { return len(ops) == 0 }}
	hidden := api.Item{ID: "h", Title: "H", Requires: []api.Operation{"camera.preview"}}
	page := NewSession(deps, "acme", reorderableView(api.Item{ID: "a", Title: "A"}, hidden, api.Item{ID: "b", Title: "B"})).Open(&fakeHost{})
	page.Reorder([]string{"b", "a"}, "b")
	if !slices.Equal(sent, []string{"b", "h", "a"}) {
		t.Fatalf("sent %v, want the hidden item left in the middle", sent)
	}
}

func TestADropThatDoesNotNameTheShownRowsIsRefused(t *testing.T) {
	calls := 0
	deps := Deps{Invoke: func(string, api.Invocation, func(api.Result, *api.Failure)) { calls++ }, Files: fake.NewFS()}
	page := NewSession(deps, "acme", reorderableView(api.Item{ID: "a", Title: "A"}, api.Item{ID: "b", Title: "B"})).Open(&fakeHost{})
	page.Reorder([]string{"b"}, "b")
	page.Reorder([]string{"b", "b"}, "b")
	page.Reorder([]string{"b", "z"}, "b")
	if calls != 0 {
		t.Fatalf("ran the handler %d times for orders that do not name the rows", calls)
	}
}

func TestOneMoveRunsAtATime(t *testing.T) {
	var pending []func(api.Result, *api.Failure)
	deps := Deps{Invoke: func(_ string, _ api.Invocation, done func(api.Result, *api.Failure)) {
		pending = append(pending, done)
	}, Files: fake.NewFS()}
	page := NewSession(deps, "acme", reorderableView(api.Item{ID: "a", Title: "A"}, api.Item{ID: "b", Title: "B"})).Open(&fakeHost{})
	page.Reorder([]string{"b", "a"}, "b")
	page.Reorder([]string{"a", "b"}, "a")
	if len(pending) != 1 {
		t.Fatalf("started %d saves, want one while the first is unanswered", len(pending))
	}
	pending[0](api.Result{}, &api.Failure{Message: "no"})
	if got := rowTitles(page.Search("")); !slices.Equal(got, []string{"A", "B"}) {
		t.Fatalf("rows after a failed save = %v, want the old order back", got)
	}
}

func TestAViewWithRowsThatDragFilesOutIsNotReorderable(t *testing.T) {
	view := reorderableView(api.Item{ID: "a", Title: "A", File: &api.FileRef{Path: filepath.Join(t.TempDir(), "a.txt")}})
	page := NewSession(Deps{Files: fake.NewFS()}, "acme", view).Open(&fakeHost{})
	if page.Reorder != nil {
		t.Fatal("a list whose rows drag files out is reorderable")
	}
}

func TestMoveIDsPutsTheRowBeforeTheTarget(t *testing.T) {
	ids := []string{"a", "b", "c", "d"}
	cases := []struct {
		from, to int
		want     []string
	}{
		{2, 0, []string{"c", "a", "b", "d"}},
		{0, 2, []string{"b", "a", "c", "d"}},
		{1, 4, []string{"a", "c", "d", "b"}},
	}
	for _, c := range cases {
		if got := moveIDs(ids, c.from, c.to); !slices.Equal(got, c.want) {
			t.Fatalf("moveIDs(%d, %d) = %v, want %v", c.from, c.to, got, c.want)
		}
	}
}
