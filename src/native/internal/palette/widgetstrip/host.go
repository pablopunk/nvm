package widgetstrip

import (
	"context"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/safego"
	"github.com/pablopunk/nvm/native/internal/search"
)

// refreshEvery is how often the cards render again while the palette shows, so a track's progress or a meeting that
// just started stays current without a summon.
const refreshEvery = 5 * time.Second

// renderTimeout bounds one render of every extension's widgets; the Widgets budget bounds each extension.
const renderTimeout = 5 * time.Second

// actionSettle is how long after a card's action the cards render again, so a play or pause shows.
const actionSettle = 400 * time.Millisecond

// Source is the extensions that draw widgets and their renders.
type Source interface {
	WidgetExtensions() []string
	Widgets(ctx context.Context, id string) ([]api.Widget, *api.Failure, error)
	// Icon is the icon an extension names in its manifest, or "".
	Icon(id string) string
}

// Deps are the host's ports. Source is nil while extensions load. OnUI runs a function on the UI thread, Redraw
// draws the palette again, Action maps a card's action to one the palette runs for its extension, as a root row's
// action is, and LoadImage decodes a card's picture.
type Deps struct {
	Source    func() Source
	Layout    *Layout
	OnUI      func(func())
	Redraw    func()
	Action    func(extID string, action api.Action) search.Action
	LoadImage func(ctx context.Context, ref string) *ui.Bitmap
}

// Host keeps the last good cards of each shown extension and draws them in the root's strip. A render that fails keeps
// what the extension showed before; an extension that stops offering widgets, or that the user hides, loses its cards.
type Host struct {
	deps Deps

	mu    sync.Mutex
	order []string
	byExt map[string][]api.Widget
	// mapped are each extension's cards' actions as the palette runs them, made once per render of those cards.
	mapped map[string][]mappedActions
	// stale marks the extensions whose last render failed, so their cards show what they showed before, marked.
	stale   map[string]bool
	images  map[string]*ui.Bitmap
	loading map[string]bool
	tick    chan struct{}

	version   atomic.Uint64
	rendering atomic.Bool
	visible   atomic.Bool
}

// New is a host with no cards yet.
func New(deps Deps) *Host {
	return &Host{deps: deps, byExt: map[string][]api.Widget{}, mapped: map[string][]mappedActions{}, stale: map[string]bool{},
		images: map[string]*ui.Bitmap{}, loading: map[string]bool{}}
}

// Strip is the root view's widget strip over these cards.
func (h *Host) Strip() *palette.WidgetStrip {
	return &palette.WidgetStrip{Cards: h.cards, Version: h.version.Load}
}

// Layout is the user's choice of shown extensions and their order.
func (h *Host) Layout() *Layout { return h.deps.Layout }

// Extensions are the extensions that draw widgets, in the user's order, shown or not.
func (h *Host) Extensions() []string {
	source := h.deps.Source()
	if source == nil {
		return nil
	}
	return h.deps.Layout.Arrange(source.WidgetExtensions())
}

// OnShown renders the cards now and every refreshEvery until the palette hides.
func (h *Host) OnShown() {
	h.Render()
	if h.visible.Swap(true) {
		return
	}
	stop := make(chan struct{})
	h.mu.Lock()
	h.tick = stop
	h.mu.Unlock()
	safego.Go("widgets.refresh", func(ctx context.Context) {
		ticker := time.NewTicker(refreshEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stop:
				return
			case <-ticker.C:
				h.Render()
			}
		}
	})
}

// OnHidden stops the refreshes; the cards stay, so the next summon shows them at once.
func (h *Host) OnHidden() {
	if !h.visible.Swap(false) {
		return
	}
	h.mu.Lock()
	if h.tick != nil {
		close(h.tick)
		h.tick = nil
	}
	h.mu.Unlock()
}

// Render asks every shown extension for its cards, off the UI thread, and shows each extension's cards as they
// arrive, so a slow extension never holds the others back. A render already in flight absorbs this one.
func (h *Host) Render() {
	source := h.deps.Source()
	if source == nil || !h.rendering.CompareAndSwap(false, true) {
		return
	}
	safego.Go("widgets.render", func(ctx context.Context) {
		defer h.rendering.Store(false)
		ctx, cancel := context.WithTimeout(ctx, renderTimeout)
		defer cancel()
		ids := h.shownExtensions(source)
		h.redrawIf(h.list(ids))
		var wg sync.WaitGroup
		for _, id := range ids {
			wg.Go(func() {
				widgets, failure, err := source.Widgets(ctx, id)
				if failure != nil || err != nil {
					h.redrawIf(h.markStale(id))
					return
				}
				h.redrawIf(h.apply(id, widgets))
			})
		}
		wg.Wait()
	})
}

func (h *Host) shownExtensions(source Source) []string {
	var shown []string
	for _, id := range h.deps.Layout.Arrange(source.WidgetExtensions()) {
		if h.deps.Layout.Shown(id) {
			shown = append(shown, id)
		}
	}
	return shown
}

// LayoutChanged redraws the strip in the user's new order at once, then renders an extension just shown.
func (h *Host) LayoutChanged() {
	if source := h.deps.Source(); source != nil {
		h.redrawIf(h.list(h.shownExtensions(source)))
	}
	h.Render()
}

// redrawIf draws the strip again on the UI thread, only when its cards changed: a hop to the UI thread redraws every
// palette, so a render that changed nothing never makes one.
func (h *Host) redrawIf(changed bool) {
	if changed {
		h.deps.OnUI(h.bump)
	}
}

// list keeps the cards of the shown extensions in the user's order, drops the rest, and reports whether that changed.
func (h *Host) list(ids []string) bool {
	h.mu.Lock()
	changed := !slices.Equal(h.order, ids)
	kept := make(map[string][]api.Widget, len(ids))
	for _, id := range ids {
		if widgets, ok := h.byExt[id]; ok {
			kept[id] = widgets
		}
	}
	changed = changed || len(kept) != len(h.byExt)
	for id := range h.mapped {
		if _, ok := kept[id]; !ok {
			delete(h.mapped, id)
		}
	}
	for id := range h.stale {
		if _, ok := kept[id]; !ok {
			delete(h.stale, id)
		}
	}
	h.order, h.byExt = ids, kept
	h.mu.Unlock()
	return changed
}

// apply keeps an extension's new cards, which are no longer stale, and reports whether that changed what the strip
// shows. A render that failed never gets here, so the extension keeps the cards it showed before.
func (h *Host) apply(id string, widgets []api.Widget) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !slices.Contains(h.order, id) {
		return false
	}
	wasStale := h.stale[id]
	delete(h.stale, id)
	if reflect.DeepEqual(h.byExt[id], widgets) {
		return wasStale
	}
	h.byExt[id] = widgets
	delete(h.mapped, id)
	return true
}

// markStale marks the cards of an extension whose render failed, and reports whether that changed what the strip
// shows: an extension that has no cards yet shows none.
func (h *Host) markStale(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, shown := h.byExt[id]; !shown || h.stale[id] {
		return false
	}
	h.stale[id] = true
	return true
}

// shown are the extensions whose cards show, in the user's order.
func (h *Host) shown() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.order)
}

func (h *Host) bump() {
	h.version.Add(1)
	h.deps.Redraw()
}
