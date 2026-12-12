package widgetstrip

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/search"
)

func TestFailedImagesRetryWithCappedBackoff(t *testing.T) {
	clock := fake.NewClock()
	h := New(Deps{Clock: clock, Redraw: func() {}})
	ref := "https://example.com/art.png"
	h.keepImage(ref, nil)
	if !h.imageRetryPending(ref) {
		t.Fatal("first failure did not defer retry")
	}
	clock.Advance(imageRetryBase)
	if h.imageRetryPending(ref) {
		t.Fatal("retry remained deferred at its deadline")
	}
	h.keepImage(ref, nil)
	if got := h.imageFailures[ref]; got.attempts != 2 || !got.retryAt.Equal(clock.Now().Add(2*imageRetryBase)) {
		t.Fatalf("second failure = %+v", got)
	}
	if got := imageRetryDelay(20); got != imageRetryMax {
		t.Fatalf("retry delay = %v, want cap %v", got, imageRetryMax)
	}
	h.keepImage(ref, &ui.Bitmap{})
	if _, ok := h.imageFailures[ref]; ok {
		t.Fatal("successful image load retained failure state")
	}
}

type gatedSource struct {
	mu      sync.Mutex
	ids     []string
	entered chan string
	release chan struct{}
}

func (s *gatedSource) WidgetExtensions() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.ids)
}
func (s *gatedSource) Widgets(_ context.Context, id string) ([]api.Widget, *api.Failure, error) {
	s.entered <- id
	if id == "a" {
		<-s.release
	}
	return nil, nil, nil
}
func (*gatedSource) Icon(string) string { return "" }

func (*gatedSource) Title(id string) string { return id }

func TestLayoutChangeDuringRenderSchedulesOneFollowupForNewIDs(t *testing.T) {
	source := &gatedSource{ids: []string{"a", "b"}, entered: make(chan string, 4), release: make(chan struct{})}
	layout := OpenLayout(nil)
	layout.SetShown("b", false)
	h := New(Deps{Source: func() Source { return source }, Layout: layout, OnUI: func(fn func()) { fn() }, Redraw: func() {}})
	h.Render()
	if got := <-source.entered; got != "a" {
		t.Fatalf("initial render requested %q", got)
	}
	layout.SetShown("a", false)
	layout.SetShown("b", true)
	h.LayoutChanged()
	close(source.release)
	select {
	case got := <-source.entered:
		if got != "b" {
			t.Fatalf("follow-up requested %q, want b", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("layout change did not schedule follow-up render")
	}
}

func TestCardsMapTheirActionsRowsAndTheHostsOwn(t *testing.T) {
	var mapped []string
	h := New(Deps{Layout: OpenLayout(nil), Source: func() Source { return nil }, OnUI: func(fn func()) { fn() }, Redraw: func() {},
		Action: func(extID string, action api.Action) search.Action {
			mapped = append(mapped, extID+":"+action.Title)
			return search.Action{Title: action.Title, Run: func(search.Host) {}}
		}})
	open, next, join := api.OpenURL("Open", "https://example.com"), api.Run("next", "Next", nil), api.Run("join", "Join", nil)
	h.list([]string{"x", "y"})
	h.apply("x", []api.Widget{{ID: "list", Actions: []api.Action{open, next},
		List: &api.ListCard{Header: "Today", Items: []api.ListItem{{Title: "Standup", Action: &join}, {Title: "Lunch"}}}}})
	h.apply("y", []api.Widget{{ID: "rings", Gauge: &api.GaugeCard{Rings: []api.GaugeRing{{Value: "9%", Label: "Weekly", Fraction: 0.09}}}},
		{ID: "spx", Trend: &api.TrendCard{Label: "S&P 500", Value: "7,046.57", Points: []float64{1, 3, 2}}}})

	cards := h.cards()
	if len(cards) != 3 {
		t.Fatalf("cards = %d", len(cards))
	}
	if got := titles(cards[0].Actions); !slices.Equal(got, []string{"Open", "Next"}) {
		t.Fatalf("first card's own actions = %v", got)
	}
	if got := titles(cards[0].HostActions); !slices.Equal(got, []string{"Move Right", "Hide Widgets"}) {
		t.Fatalf("first extension's host actions = %v", got)
	}
	if len(cards[1].Actions) != 0 {
		t.Fatalf("a card without actions of its own got %v", titles(cards[1].Actions))
	}
	if got := titles(cards[1].HostActions); !slices.Equal(got, []string{"Move Left", "Hide Widgets"}) {
		t.Fatalf("last extension's host actions = %v", got)
	}
	for _, a := range append(cards[0].HostActions, cards[1].HostActions...) {
		if a.Key != 0 || a.Mods != 0 || a.Label != "" {
			t.Fatalf("host action %q has a default shortcut", a.Title)
		}
	}
	if len(cards[0].ItemActions) != 2 || cards[0].ItemActions[0] == nil || cards[0].ItemActions[1] != nil {
		t.Fatalf("item actions = %+v", cards[0].ItemActions)
	}
	if cards[1].Card.Rings[0].Value != "9%" || len(cards[2].Card.Points) != 3 || cards[0].Key == cards[1].Key {
		t.Fatalf("cards = %+v", cards)
	}
	h.cards()
	if !slices.Equal(mapped, []string{"x:Open", "x:Next", "x:Join"}) {
		t.Fatalf("actions mapped %v, want once per render", mapped)
	}

	moveRight := cards[0].HostActions[0]
	moveRight.Run(nil)
	if got := h.deps.Layout.Arrange([]string{"x", "y"}); !slices.Equal(got, []string{"y", "x"}) {
		t.Fatalf("after Move Right the strip shows %v", got)
	}
	cards[0].HostActions[1].Run(nil)
	if h.deps.Layout.Shown("x") {
		t.Fatal("Hide Widgets left the extension's cards shown")
	}
}

func titles(actions []search.Action) []string {
	out := make([]string, len(actions))
	for i, a := range actions {
		out[i] = a.Title
	}
	return out
}

// TestAFailedRenderMarksTheLastGoodCardsStale checks a render that fails keeps what the extension showed, marked stale,
// and that the next good render clears the mark.
func TestAFailedRenderMarksTheLastGoodCardsStale(t *testing.T) {
	h := New(Deps{Layout: OpenLayout(nil), Source: func() Source { return nil }, OnUI: func(fn func()) { fn() }, Redraw: func() {},
		Action: func(string, api.Action) search.Action { return search.Action{} }})
	h.list([]string{"x", "y"})
	if h.markStale("y") {
		t.Fatal("an extension with no cards yet was marked stale")
	}
	stat := []api.Widget{{ID: "w", Stat: &api.StatCard{Value: "17°", Label: "Overcast"}}}
	h.apply("x", stat)
	if !h.markStale("x") || h.markStale("x") {
		t.Fatal("a failed render did not mark the cards stale once")
	}
	if cards := h.cards(); len(cards) != 1 || !cards[0].Card.Stale || cards[0].Card.Value != "17°" {
		t.Fatalf("stale cards = %+v", cards)
	}
	if !h.apply("x", stat) || h.cards()[0].Card.Stale {
		t.Fatal("a good render with the same cards kept the stale mark")
	}
}
