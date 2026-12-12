package widgetstrip

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

type namedSource struct{}

func (namedSource) WidgetExtensions() []string { return []string{"x"} }
func (namedSource) Icon(string) string         { return "mail" }
func (namedSource) Title(string) string        { return "Inbox" }
func (namedSource) Widgets(context.Context, string) ([]api.Widget, *api.Failure, error) {
	return nil, nil, nil
}

// TestRefusedCardsShowTheHostsCardUntilARenderPasses checks an extension whose cards the host refuses shows one card
// of the host's, with its icon and title, that says it needs updating and opens its own AI chat with a message naming
// the refusal; a failed render does not show it, and a render that passes brings the extension's cards back.
func TestRefusedCardsShowTheHostsCardUntilARenderPasses(t *testing.T) {
	var drafts []string
	h := New(Deps{Layout: OpenLayout(nil), Source: func() Source { return namedSource{} }, OnUI: func(fn func()) { fn() }, Redraw: func() {},
		Action: func(string, api.Action) search.Action { return search.Action{} },
		Tweak: func(extID, draft string) search.Action {
			return search.Action{Title: "Tweak", Run: func(search.Host) { drafts = append(drafts, extID+": "+draft) }}
		}})
	h.list([]string{"x"})
	stat := []api.Widget{{ID: "w", Stat: &api.StatCard{Value: "3", Label: "Unread"}}}
	h.apply("x", stat)

	reason := `widget "old": it sets no card type`
	if !h.refuse("x", reason) || h.refuse("x", reason) {
		t.Fatal("a refused render did not show the host's card once")
	}
	cards := h.cards()
	if len(cards) != 1 {
		t.Fatalf("cards = %+v; want the host's card alone", cards)
	}
	notice := cards[0]
	if notice.Card.Kind != design.WidgetNotice || notice.Card.Title != "Inbox" || notice.Card.Icon != "mail" ||
		notice.Card.Label != design.WidgetNeedsUpdate {
		t.Fatalf("notice = %+v", notice.Card)
	}
	if got := titles(notice.Actions); !slices.Equal(got, []string{"Tweak with AI"}) {
		t.Fatalf("notice actions = %v; want Tweak with AI first", got)
	}
	if got := titles(notice.HostActions); !slices.Contains(got, "Hide Widgets") {
		t.Fatalf("notice host actions = %v; want the layout actions", got)
	}
	notice.Actions[0].Run(nil)
	if len(drafts) != 1 || !strings.HasPrefix(drafts[0], "x: ") || !strings.Contains(drafts[0], reason) || !strings.Contains(drafts[0], "Stat, List, Gauge, Trend or Media") {
		t.Fatalf("Tweak with AI drafted %q; want the refusal and the card types", drafts)
	}

	if h.markStale("x") {
		t.Fatal("a failed render marked the host's card stale")
	}
	if !h.apply("x", stat) {
		t.Fatal("a render that passed did not replace the host's card")
	}
	if cards := h.cards(); len(cards) != 1 || cards[0].Card.Kind != design.WidgetStat || cards[0].Card.Value != "3" {
		t.Fatalf("after a good render cards = %+v", cards)
	}

	h.refuse("x", reason)
	if !h.list(nil) || len(h.cards()) != 0 || len(h.refused) != 0 {
		t.Fatal("hiding the extension kept the host's card")
	}
}

func TestNoticeKeyIsOutsideTheExtensionCardNamespace(t *testing.T) {
	h := New(Deps{Layout: OpenLayout(nil), Source: func() Source { return namedSource{} }})
	h.list([]string{"x"})
	h.refuse("x", "widget has no type")
	key := h.cards()[0].Key
	if !strings.HasPrefix(key, noticeKeyPrefix) || key == cardKey("x", "\x00needs-update") {
		t.Fatalf("notice used an extension card key: %q", key)
	}
}

type queuedRenderSource struct {
	namedSource
	started chan struct{}
	release chan struct{}
}

func (s queuedRenderSource) Widgets(ctx context.Context, _ string) ([]api.Widget, *api.Failure, error) {
	select {
	case s.started <- struct{}{}:
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
	select {
	case <-s.release:
		return nil, nil, nil
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
}

func TestRenderRequestsDuringAFlightShareOneFollowUp(t *testing.T) {
	source := queuedRenderSource{started: make(chan struct{}, 3), release: make(chan struct{})}
	h := New(Deps{Layout: OpenLayout(nil), Source: func() Source { return source }, OnUI: func(fn func()) { fn() }, Redraw: func() {}})
	t.Cleanup(func() { close(source.release) })
	waitForRender := func() {
		t.Helper()
		select {
		case <-source.started:
		case <-time.After(time.Second):
			t.Fatal("render did not start")
		}
	}
	h.Render()
	waitForRender()
	h.Render()
	h.Render()
	source.release <- struct{}{}
	waitForRender()
	h.mu.Lock()
	pending := h.renderAgain
	h.mu.Unlock()
	if pending {
		t.Fatal("requests during the first render queued more than one follow-up")
	}
}

func TestStripPublishesCardsOnlyWithItsUIUpdate(t *testing.T) {
	var pending func()
	var redrawnKey string
	h := New(Deps{
		Layout: OpenLayout(nil), Source: func() Source { return namedSource{} },
		OnUI: func(fn func()) { pending = fn },
	})
	strip := h.Strip()
	h.deps.Redraw = func() { redrawnKey = strip.Cards()[0].Key }
	h.list([]string{"x"})
	h.redrawIf(h.apply("x", []api.Widget{{ID: "a", Stat: &api.StatCard{Value: "3", Label: "Unread"}}}))
	pending()
	h.redrawIf(h.apply("x", []api.Widget{{ID: "b", Stat: &api.StatCard{Value: "4", Label: "Unread"}}}))
	if got := strip.Cards()[0].Key; got != cardKey("x", "a") {
		t.Fatalf("before the UI update, the strip published %q", got)
	}
	pending()
	if redrawnKey != cardKey("x", "b") {
		t.Fatalf("the UI did not reconcile focus against the new card: %q", redrawnKey)
	}
}
