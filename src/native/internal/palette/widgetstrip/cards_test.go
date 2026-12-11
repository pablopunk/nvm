package widgetstrip

import (
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

func TestCardsMapTheirActionsRowsAndTheHostsOwn(t *testing.T) {
	var mapped []string
	h := New(Deps{Layout: OpenLayout(nil), Source: func() Source { return nil }, OnUI: func(fn func()) { fn() }, Redraw: func() {},
		Action: func(extID string, action api.Action) search.Action {
			mapped = append(mapped, extID+":"+action.Title)
			return search.Action{Title: action.Title, Run: func(search.Host) {}}
		}})
	open, next, join := api.OpenURL("Open", "https://example.com"), api.Run("next", "Next", nil), api.Run("join", "Join", nil)
	h.list([]string{"x", "y"})
	h.apply("x", []api.Widget{{ID: "list", Header: "Today", Action: &open, Actions: []api.Action{next},
		Rows: []api.WidgetRow{{Title: "Standup", Action: &join}, {Title: "Lunch"}}}})
	h.apply("y", []api.Widget{{ID: "rings", Rings: []api.WidgetRing{{Value: "9%", Label: "Weekly", Fraction: 0.09}}},
		{ID: "spx", Header: "S&P 500", Title: "7,046.57", Chart: []float64{1, 3, 2}}})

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
	if len(cards[0].RowActions) != 2 || cards[0].RowActions[0] == nil || cards[0].RowActions[1] != nil {
		t.Fatalf("row actions = %+v", cards[0].RowActions)
	}
	if cards[1].Card.Rings[0].Value != "9%" || len(cards[2].Card.Chart) != 3 || cards[0].Key == cards[1].Key {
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
