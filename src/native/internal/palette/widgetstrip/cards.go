package widgetstrip

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/safego"
	"github.com/pablopunk/nvm/native/internal/search"
)

// maxCards is how many cards fit side by side in the palette.
const maxCards = 3

// maxImages caps the decoded pictures kept, such as the album art of the last tracks.
const maxImages = 16

// cards are the strip's cards in the user's order, at most the strip's width of them.
func (h *Host) cards() []palette.WidgetCard {
	h.mu.Lock()
	defer h.mu.Unlock()
	var cards []palette.WidgetCard
	for _, id := range h.order {
		for i, widget := range h.byExt[id] {
			cards = append(cards, h.cardLocked(id, i, widget))
			if len(cards) == maxCards {
				return cards
			}
		}
	}
	return cards
}

// iconOf is the icon a card draws: the one it names, or its extension's when the palette cannot draw that name. A card
// that names no icon draws none.
func (h *Host) iconOf(extID, icon string) string {
	if icon == "" || design.HasIcon(icon) {
		return icon
	}
	if source := h.deps.Source(); source != nil {
		if own := source.Icon(extID); design.HasIcon(own) {
			return own
		}
	}
	return ""
}

// cardKey names a card across renders: its extension and its own id.
func cardKey(extID, id string) string { return extID + "\x00" + id }

func (h *Host) cardLocked(extID string, i int, widget api.Widget) palette.WidgetCard {
	card := design.WidgetCardData{
		Title: widget.Title, Subtitle: widget.Subtitle, Detail: widget.Detail, DetailSubtitle: widget.DetailSubtitle,
		Icon: h.iconOf(extID, widget.Icon), Header: widget.Header, Tone: string(widget.Accent), Image: h.imageLocked(widget.Image),
	}
	if widget.Progress != nil {
		card.Progress, card.HasProgress = float32(*widget.Progress), true
	}
	for _, row := range widget.Rows {
		card.Rows = append(card.Rows, design.WidgetCardRow{Title: row.Title, Accessory: row.Accessory, Tone: string(row.Color)})
	}
	for _, ring := range widget.Rings {
		card.Rings = append(card.Rings, design.WidgetCardRing{Value: ring.Value, Label: ring.Label, Tone: string(ring.Color), Fraction: float32(ring.Fraction)})
	}
	for _, value := range widget.Chart {
		card.Chart = append(card.Chart, float32(value))
	}
	mapped := h.actionsLocked(extID, i, widget)
	return palette.WidgetCard{Key: cardKey(extID, widget.ID), Card: card,
		Actions: append(slices.Clip(mapped.card), h.layoutActionsLocked(extID)...), RowActions: mapped.rows}
}

// mappedActions are a card's actions as the palette runs them: the card's own, and each row's, nil where it has none.
type mappedActions struct {
	card []search.Action
	rows []*search.Action
}

// actionsLocked maps card i of an extension's actions once per render of its cards, so keys and redraws in between
// reuse them.
func (h *Host) actionsLocked(extID string, i int, widget api.Widget) mappedActions {
	cached := h.mapped[extID]
	if i < len(cached) {
		return cached[i]
	}
	var mapped mappedActions
	for _, action := range widget.CardActions() {
		mapped.card = append(mapped.card, h.settle(h.deps.Action(extID, action)))
	}
	for _, row := range widget.Rows {
		var action *search.Action
		if row.Action != nil {
			a := h.settle(h.deps.Action(extID, *row.Action))
			action = &a
		}
		mapped.rows = append(mapped.rows, action)
	}
	if i == len(cached) {
		h.mapped[extID] = append(cached, mapped)
	}
	return mapped
}

// settle renders the cards again once an action has had time to act, so a play or pause shows.
func (h *Host) settle(action search.Action) search.Action {
	run := action.Run
	if run == nil {
		return action
	}
	action.Run = func(host search.Host) {
		run(host)
		time.AfterFunc(actionSettle, h.Render)
	}
	return action
}

// layoutActionsLocked are the host's own actions on a card, after the card's: move its extension's cards along the
// strip, with ⌘⌥← and ⌘⌥→, where there is room, and hide them.
func (h *Host) layoutActionsLocked(extID string) []search.Action {
	var actions []search.Action
	place := slices.Index(h.order, extID)
	if place > 0 {
		actions = append(actions, h.moveAction("Move Left", extID, -1, ui.KeyLeft, "⌃⌥←"))
	}
	if place >= 0 && place < len(h.order)-1 {
		actions = append(actions, h.moveAction("Move Right", extID, 1, ui.KeyRight, "⌃⌥→"))
	}
	return append(actions, search.Action{Title: "Hide Widgets", Dismiss: search.DismissNever, Run: func(search.Host) {
		h.deps.Layout.SetShown(extID, false)
		h.LayoutChanged()
	}})
}

func (h *Host) moveAction(title, extID string, delta int, key ui.Key, label string) search.Action {
	return search.Action{Title: title, Mods: palette.Mod | ui.Alt, Key: key, Label: palette.KeyLabel(label),
		Dismiss: search.DismissNever, Run: func(search.Host) {
			if h.deps.Layout.Move(extID, h.shown(), delta) {
				h.LayoutChanged()
			}
		}}
}

// imageLocked is the decoded picture of a card, or nil while it loads. Only data: and https: pictures load: a card
// never reads a local file.
func (h *Host) imageLocked(image *api.Image) *ui.Bitmap {
	if image == nil || !imageAllowed(image.Src) {
		return nil
	}
	ref := image.Src
	if bitmap, ok := h.images[ref]; ok {
		return bitmap
	}
	if h.loading[ref] {
		return nil
	}
	h.loading[ref] = true
	safego.Go("widgets.image", func(ctx context.Context) {
		bitmap := h.deps.LoadImage(ctx, ref)
		h.deps.OnUI(func() { h.keepImage(ref, bitmap) })
	})
	return nil
}

func (h *Host) keepImage(ref string, bitmap *ui.Bitmap) {
	h.mu.Lock()
	delete(h.loading, ref)
	if bitmap != nil {
		if len(h.images) >= maxImages {
			clear(h.images)
		}
		h.images[ref] = bitmap
	}
	h.mu.Unlock()
	if bitmap != nil {
		h.bump()
	}
}

func imageAllowed(ref string) bool {
	if strings.HasPrefix(ref, "data:image/") {
		return true
	}
	parsed, err := url.Parse(ref)
	return err == nil && strings.EqualFold(parsed.Scheme, "https") && parsed.Host != ""
}
