package extview

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func TestLoadMoreDropsResultsAfterItemReplacement(t *testing.T) {
	var finish func(api.Result, *api.Failure)
	s := NewSession(Deps{Invoke: func(_ string, _ api.Invocation, done func(api.Result, *api.Failure)) {
		finish = done
	}}, "acme.list", listItems(api.Item{ID: "original"}))
	s.hasMore = true
	s.loadMore(&fakeHost{}, api.ActionRef{ID: "next"})
	if finish == nil {
		t.Fatal("pagination did not start")
	}
	s.Apply(api.ViewPatch{Mode: api.PatchReplace, Items: []api.Item{{ID: "replacement"}}})
	finish(api.Result{Patch: &api.ViewPatch{Items: []api.Item{{ID: "old-page"}}}}, nil)
	if len(s.items) != 1 || s.items[0].ID != "replacement" || !s.hasMore {
		t.Fatalf("late page changed the replacement: items=%v hasMore=%t", s.items, s.hasMore)
	}
}
