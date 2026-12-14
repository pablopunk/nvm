package widgetstrip

import (
	"context"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/platform"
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
	// Title is an extension's title, or its id.
	Title(id string) string
}

// Deps are the host's ports. Source is nil while extensions load. OnUI runs a function on the UI thread, Redraw
// draws the palette again, Action maps a card's action to one the palette runs for its extension, as a root row's
// action is, LoadImage decodes a card's picture, and Tweak opens the extension's own AI chat with draft in its composer,
// as its Tweak with AI does. ExtensionActions are what an extension's row adds to its menu, such as Tweak with AI, which
// its cards' menus list too.
type Deps struct {
	Source    func() Source
	Layout    *Layout
	OnUI      func(func())
	Redraw    func()
	Action    func(extID string, action api.Action) search.Action
	LoadImage func(ctx context.Context, ref string) *ui.Bitmap
	Tweak     func(extID, draft string) search.Action
	Clock     platform.Clock

	ExtensionActions func(extID string) []search.Action
}

// Host keeps the last good cards of each shown extension and draws them in the root's strip. A render that fails keeps
// what the extension showed before; a render whose cards the host refuses shows the host's card asking for an update in
// their place, until a render passes; an extension that stops offering widgets, or that the user hides, loses its cards.
type Host struct {
	deps Deps

	mu    sync.Mutex
	order []string
	byExt map[string][]api.Widget
	// mapped are each extension's cards' actions as the palette runs them, made once per render of those cards.
	mapped map[string][]mappedActions
	// stale marks the extensions whose last render failed, so their cards show what they showed before, marked.
	stale map[string]bool
	// refused holds, for the extensions whose last render the host refused, why: they show the host's card asking for
	// an update instead of their own.
	refused map[string]widgetRefusal
	// extIcons is each extension's own icon, read before the lock so drawing a card never calls into the manager while
	// it holds the host's lock.
	extIcons map[string]string
	// extActions are each extension's row actions, read once before the lock for the same reason.
	extActions    map[string][]search.Action
	images        map[string]*ui.Bitmap
	loading       map[string]bool
	imageFailures map[string]imageFailure
	tick          chan struct{}

	published atomic.Pointer[[]palette.WidgetCard]
	version   atomic.Uint64
	visible   atomic.Bool

	rendering, renderAgain bool
}

// New is a host with no cards yet.
func New(deps Deps) *Host {
	return &Host{deps: deps, byExt: map[string][]api.Widget{}, mapped: map[string][]mappedActions{}, stale: map[string]bool{},
		refused: map[string]widgetRefusal{}, extIcons: map[string]string{}, extActions: map[string][]search.Action{}, images: map[string]*ui.Bitmap{}, loading: map[string]bool{}, imageFailures: map[string]imageFailure{}}
}

// Strip is the root view's widget strip over these cards.
func (h *Host) Strip() *palette.WidgetStrip {
	return &palette.WidgetStrip{Cards: h.publishedCards, Version: h.version.Load}
}

func (h *Host) publishedCards() []palette.WidgetCard {
	if cards := h.published.Load(); cards != nil {
		return *cards
	}
	return nil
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
				h.requestRender(false)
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

// Render asks every shown extension for cards off the UI thread. Requests made during a pass share one follow-up.
func (h *Host) Render() { h.requestRender(true) }

func (h *Host) requestRender(followUp bool) {
	h.mu.Lock()
	if h.rendering {
		h.renderAgain = h.renderAgain || followUp
		h.mu.Unlock()
		return
	}
	h.rendering = true
	h.mu.Unlock()
	safego.Go("widgets.render", func(ctx context.Context) {
		for {
			_ = safego.Run("widgets.render.pass", func(ctx context.Context) error {
				h.render(ctx)
				return nil
			}, safego.WithContext(ctx))
			h.mu.Lock()
			again := h.renderAgain && ctx.Err() == nil
			h.renderAgain, h.rendering = false, again
			h.mu.Unlock()
			if !again {
				return
			}
		}
	})
}

func (h *Host) render(ctx context.Context) {
	source := h.deps.Source()
	if source == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, renderTimeout)
	defer cancel()
	ids := h.shownExtensions(source)
	h.redrawIf(h.list(ids))
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Go(func() {
			widgets, failure, err := source.Widgets(ctx, id)
			switch {
			case err == nil && failure != nil && failure.Code == api.CodeInvalid:
				h.redrawIf(h.refuse(id, failure.Message))
			case failure != nil || err != nil:
				h.redrawIf(h.markStale(id))
			default:
				h.redrawIf(h.apply(id, widgets))
			}
		})
	}
	wg.Wait()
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
	for id := range h.refused {
		if !slices.Contains(ids, id) {
			delete(h.refused, id)
			changed = true
		}
	}
	for id := range h.mapped {
		_, hasCards := kept[id]
		_, hasNotice := h.refused[id]
		if !hasCards && !hasNotice {
			delete(h.mapped, id)
		}
	}
	for id := range h.stale {
		if _, ok := kept[id]; !ok {
			delete(h.stale, id)
		}
	}
	for id := range h.extActions {
		if !slices.Contains(ids, id) {
			delete(h.extActions, id)
		}
	}
	h.order, h.byExt = ids, kept
	h.mu.Unlock()
	return changed
}

// apply keeps an extension's new cards, which are no longer stale, and reports whether that changed what the strip
// shows. A render that failed never gets here, so the extension keeps the cards it showed before.
func (h *Host) apply(id string, widgets []api.Widget) bool {
	icon := ""
	if source := h.deps.Source(); source != nil {
		icon = source.Icon(id)
	}
	extActions := h.extensionActionsOnce(id)
	h.mu.Lock()
	defer h.mu.Unlock()
	if !slices.Contains(h.order, id) {
		return false
	}
	if _, known := h.extActions[id]; !known {
		h.extActions[id] = extActions
	}
	iconChanged := h.extIcons[id] != icon
	h.extIcons[id] = icon
	wasStale := h.stale[id]
	_, wasRefused := h.refused[id]
	delete(h.stale, id)
	delete(h.refused, id)
	if wasRefused {
		delete(h.mapped, id)
	}
	if reflect.DeepEqual(h.byExt[id], widgets) {
		for _, widget := range widgets {
			if widget.Media != nil && widget.Media.Art != nil {
				if _, failed := h.imageFailures[widget.Media.Art.Src]; failed {
					h.imageLocked(widget.Media.Art)
				}
			}
		}
		return wasStale || wasRefused || iconChanged
	}
	h.byExt[id] = widgets
	delete(h.mapped, id)
	return true
}

// extensionActionsOnce reads an extension's row actions the first time its cards render; later renders reuse them.
func (h *Host) extensionActionsOnce(id string) []search.Action {
	h.mu.Lock()
	_, known := h.extActions[id]
	h.mu.Unlock()
	if known || h.deps.ExtensionActions == nil {
		return nil
	}
	return h.deps.ExtensionActions(id)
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

// refuse shows the host's card asking for an update in place of an extension's cards, because the host refused its
// render for reason, and reports whether that changed what the strip shows.
func (h *Host) refuse(id, reason string) bool {
	refusal := widgetRefusal{reason: reason, title: id}
	if source := h.deps.Source(); source != nil {
		refusal.title = source.Title(id)
		if icon := source.Icon(id); design.HasIcon(icon) {
			refusal.icon = icon
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !slices.Contains(h.order, id) || h.refused[id] == refusal {
		return false
	}
	h.refused[id] = refusal
	delete(h.byExt, id)
	delete(h.stale, id)
	delete(h.mapped, id)
	return true
}

// shown are the extensions whose cards show, in the user's order.
func (h *Host) shown() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.order)
}

func (h *Host) bump() {
	// Publish on the UI thread, in the same update that reconciles keyboard focus.
	cards := h.cards()
	h.published.Store(&cards)
	h.version.Add(1)
	h.deps.Redraw()
}
