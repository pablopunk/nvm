package app

import (
	"context"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/palette/extview"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// widgetRefreshEvery is how often the root's widgets render again while the palette shows, so a track's progress or a
// meeting that just started stays current without a summon.
const widgetRefreshEvery = 5 * time.Second

// widgetRenderTimeout bounds one render of every extension's widgets; the Widgets budget bounds each extension.
const widgetRenderTimeout = 3 * time.Second

// widgetActionSettle is how long after a card's action the cards render again, so a play or pause shows.
const widgetActionSettle = 400 * time.Millisecond

// rootWidgets keeps the last good cards of each extension and draws them in the root's strip. A render that fails keeps
// what the extension showed before; an extension that stops offering widgets loses its cards.
type rootWidgets struct {
	p *App

	mu      sync.Mutex
	order   []string
	byExt   map[string][]api.Widget
	images  map[string]*ui.Bitmap
	loading map[string]bool

	version   atomic.Uint64
	rendering atomic.Bool
	visible   atomic.Bool
	tick      chan struct{}
}

func newRootWidgets(p *App) *rootWidgets {
	return &rootWidgets{p: p, byExt: map[string][]api.Widget{}, images: map[string]*ui.Bitmap{}, loading: map[string]bool{}}
}

// strip is the root view's widget strip over these cards.
func (w *rootWidgets) strip() *palette.WidgetStrip {
	return &palette.WidgetStrip{Cards: w.cards, Version: w.version.Load}
}

// onShown renders the cards now and every widgetRefreshEvery until the palette hides.
func (w *rootWidgets) onShown() {
	w.render()
	if w.visible.Swap(true) {
		return
	}
	stop := make(chan struct{})
	w.mu.Lock()
	w.tick = stop
	w.mu.Unlock()
	safego.Go("widgets.refresh", func(ctx context.Context) {
		ticker := time.NewTicker(widgetRefreshEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stop:
				return
			case <-ticker.C:
				w.render()
			}
		}
	})
}

// onHidden stops the refreshes; the cards stay, so the next summon shows them at once.
func (w *rootWidgets) onHidden() {
	if !w.visible.Swap(false) {
		return
	}
	w.mu.Lock()
	if w.tick != nil {
		close(w.tick)
		w.tick = nil
	}
	w.mu.Unlock()
}

// render asks every extension that offers widgets for its cards, off the UI thread. A render already in flight
// absorbs this one.
func (w *rootWidgets) render() {
	m := w.p.extensionManager()
	if m == nil || !w.rendering.CompareAndSwap(false, true) {
		return
	}
	safego.Go("widgets.render", func(ctx context.Context) {
		defer w.rendering.Store(false)
		ctx, cancel := context.WithTimeout(ctx, widgetRenderTimeout)
		defer cancel()
		ids := m.WidgetExtensions()
		rendered := make([][]api.Widget, len(ids))
		ok := make([]bool, len(ids))
		var wg sync.WaitGroup
		for i, id := range ids {
			wg.Add(1)
			go func() {
				defer wg.Done()
				widgets, failure, err := m.Widgets(ctx, id)
				rendered[i], ok[i] = widgets, failure == nil && err == nil
			}()
		}
		wg.Wait()
		w.p.onUI(func() { w.apply(ids, rendered, ok) })
	})
}

// apply keeps the cards of the extensions that answered, the previous cards of those that failed, and drops the
// extensions no longer listed. It redraws only when something changed.
func (w *rootWidgets) apply(ids []string, rendered [][]api.Widget, ok []bool) {
	w.mu.Lock()
	next := make(map[string][]api.Widget, len(ids))
	for i, id := range ids {
		if ok[i] {
			next[id] = rendered[i]
		} else if previous, had := w.byExt[id]; had {
			next[id] = previous
		}
	}
	changed := !sameWidgetOrder(w.order, ids) || !sameWidgets(w.byExt, next)
	w.order, w.byExt = ids, next
	w.mu.Unlock()
	if changed {
		w.bump()
	}
}

func (w *rootWidgets) bump() {
	w.version.Add(1)
	if w.p.Palette != nil {
		w.p.Redraw()
	}
}

// cards are the strip's cards in extension order, at most the strip's width of them.
func (w *rootWidgets) cards() []design.WidgetCardData {
	w.mu.Lock()
	defer w.mu.Unlock()
	var cards []design.WidgetCardData
	for _, id := range w.order {
		for _, widget := range w.byExt[id] {
			cards = append(cards, w.cardLocked(id, widget))
			if len(cards) == maxWidgetCards {
				return cards
			}
		}
	}
	return cards
}

// maxWidgetCards is how many cards fit side by side in the palette.
const maxWidgetCards = 3

func (w *rootWidgets) cardLocked(extID string, widget api.Widget) design.WidgetCardData {
	card := design.WidgetCardData{
		Title: widget.Title, Subtitle: widget.Subtitle, Detail: widget.Detail, DetailSubtitle: widget.DetailSubtitle,
		Icon: widget.Icon, Header: widget.Header, Tone: string(widget.Accent), Image: w.imageLocked(widget.Image),
	}
	if widget.Progress != nil {
		card.Progress, card.HasProgress = float32(*widget.Progress), true
	}
	for _, row := range widget.Rows {
		card.Rows = append(card.Rows, design.WidgetCardRow{Title: row.Title, Accessory: row.Accessory, Tone: string(row.Color)})
	}
	if widget.Action != nil {
		action := *widget.Action
		card.OnClick = func() { w.run(extID, action) }
	}
	return card
}

// run runs a card's action as a root row's action runs, then renders the cards again once it has had time to act.
func (w *rootWidgets) run(extID string, action api.Action) {
	m := w.p.extensionManager()
	if m == nil || w.p.Palette == nil {
		return
	}
	w.p.RunAction(extview.ActionFor(w.p.extensionViewDeps(m), extID, action))
	time.AfterFunc(widgetActionSettle, w.render)
}

// imageLocked is the decoded picture of a card, or nil while it loads. Only data: and https: pictures load: a card
// never reads a local file.
func (w *rootWidgets) imageLocked(image *api.Image) *ui.Bitmap {
	if image == nil || !widgetImageAllowed(image.Src) {
		return nil
	}
	ref := image.Src
	if bitmap, ok := w.images[ref]; ok {
		return bitmap
	}
	if w.loading[ref] {
		return nil
	}
	w.loading[ref] = true
	ports := w.p.ports
	safego.Go("widgets.image", func(ctx context.Context) {
		bitmap := loadExtensionBitmapContext(ctx, ports.FS, ref, ports.PublicHTTP)
		w.p.onUI(func() {
			w.mu.Lock()
			delete(w.loading, ref)
			if bitmap != nil {
				if len(w.images) >= maxWidgetImages {
					clear(w.images)
				}
				w.images[ref] = bitmap
			}
			w.mu.Unlock()
			if bitmap != nil {
				w.bump()
			}
		})
	})
	return nil
}

// maxWidgetImages caps the decoded pictures kept, such as the album art of the last tracks.
const maxWidgetImages = 16

func widgetImageAllowed(ref string) bool {
	if strings.HasPrefix(ref, "data:image/") {
		return true
	}
	parsed, err := url.Parse(ref)
	return err == nil && strings.EqualFold(parsed.Scheme, "https") && parsed.Host != ""
}

func sameWidgetOrder(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func sameWidgets(a, b map[string][]api.Widget) bool {
	if len(a) != len(b) {
		return false
	}
	for id, widgets := range a {
		if !widgetsEqual(widgets, b[id]) {
			return false
		}
	}
	return true
}

func widgetsEqual(a, b []api.Widget) bool {
	return reflect.DeepEqual(a, b)
}
