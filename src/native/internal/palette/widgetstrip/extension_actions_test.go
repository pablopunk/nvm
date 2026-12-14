package widgetstrip

import (
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

// TestCardMenusListTheExtensionsRowActionsOnce checks a card's menu lists its extension's row actions, such as Tweak
// with AI, before the layout actions, reads them once across renders, and keeps them off the host's refusal card,
// which has its own Tweak with AI.
func TestCardMenusListTheExtensionsRowActionsOnce(t *testing.T) {
	reads := 0
	h := New(Deps{Layout: OpenLayout(nil), Source: func() Source { return namedSource{} }, OnUI: func(fn func()) { fn() }, Redraw: func() {},
		Action: func(string, api.Action) search.Action { return search.Action{} },
		ExtensionActions: func(extID string) []search.Action {
			reads++
			return []search.Action{{Title: "Tweak with AI"}}
		}})
	h.list([]string{"x"})
	stat := []api.Widget{{ID: "w", Stat: &api.StatCard{Value: "3", Label: "Unread"}}}
	h.apply("x", stat)
	h.apply("x", stat)

	cards := h.cards()
	if got := titles(cards[0].HostActions); !slices.Equal(got, []string{"Tweak with AI", "Hide Widgets"}) {
		t.Fatalf("card host actions = %v", got)
	}
	if reads != 1 {
		t.Fatalf("row actions read %d times, want once", reads)
	}

	h.refuse("x", `widget "w": it sets no card type`)
	notice := h.cards()[0]
	if got := slices.Concat(titles(notice.Actions), titles(notice.HostActions)); !slices.Equal(got, []string{"Tweak with AI", "Hide Widgets"}) {
		t.Fatalf("notice actions = %v; want one Tweak with AI", got)
	}
}
