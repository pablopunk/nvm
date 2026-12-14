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
	"github.com/pablopunk/nvm/native/internal/ext/widgetcard"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/safego"
	"github.com/pablopunk/nvm/native/internal/search"
)

// maxImages caps the decoded pictures kept, such as the album art of the last tracks.
const maxImages = 16

const (
	maxImageFailures = 64
	imageRetryBase   = time.Second
	imageRetryMax    = time.Minute
)

type imageFailure struct {
	attempts int
	retryAt  time.Time
}

// cards are the strip's cards in the user's order, at most the strip's width of them.
func (h *Host) cards() []palette.WidgetCard {
	h.mu.Lock()
	defer h.mu.Unlock()
	var cards []palette.WidgetCard
	for _, id := range h.order {
		if refusal, ok := h.refused[id]; ok {
			cards = append(cards, h.noticeLocked(id, refusal))
			if len(cards) == design.WidgetStripCards {
				return cards
			}
			continue
		}
		for i, widget := range h.byExt[id] {
			cards = append(cards, h.cardLocked(id, i, widget))
			if len(cards) == design.WidgetStripCards {
				return cards
			}
		}
	}
	return cards
}

// iconOfLocked is the icon a card draws: the one it names, or its extension's when the palette cannot draw that name.
// A card that names no icon draws none.
func (h *Host) iconOfLocked(extID, icon string) string {
	if icon == "" || design.HasIcon(icon) {
		return icon
	}
	if own := h.extIcons[extID]; design.HasIcon(own) {
		return own
	}
	return ""
}

// cardKey names a card across renders: its extension and its own id.
func cardKey(extID, id string) string { return extID + "\x00" + id }

func (h *Host) cardLocked(extID string, i int, widget api.Widget) palette.WidgetCard {
	card := widgetcard.Data(widget, func(name string) string { return h.iconOfLocked(extID, name) })
	if widget.Media != nil {
		card.Image = h.imageLocked(widget.Media.Art)
	}
	card.Stale = h.stale[extID]
	mapped := h.actionsLocked(extID, i, widget)
	return palette.WidgetCard{Key: cardKey(extID, widget.ID), Card: card, Actions: mapped.card,
		HostActions: h.hostActionsLocked(extID), ItemActions: mapped.items}
}

// mappedActions are a card's actions as the palette runs them: the card's own, and each list item's, nil where it has
// none.
type mappedActions struct {
	card  []search.Action
	items []*search.Action
}

// actionsLocked maps card i of an extension's actions once per render of its cards, so keys and redraws in between
// reuse them.
func (h *Host) actionsLocked(extID string, i int, widget api.Widget) mappedActions {
	cached := h.mapped[extID]
	if i < len(cached) {
		return cached[i]
	}
	var mapped mappedActions
	for _, action := range widget.Actions {
		mapped.card = append(mapped.card, h.settle(h.deps.Action(extID, action)))
	}
	if widget.List != nil {
		for _, item := range widget.List.Items {
			var action *search.Action
			if item.Action != nil {
				a := h.settle(h.deps.Action(extID, *item.Action))
				action = &a
			}
			mapped.items = append(mapped.items, action)
		}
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

// hostActionsLocked are the host's own actions on a card, which its action menu lists after the card's: its
// extension's row actions, such as Tweak with AI, then the layout actions.
func (h *Host) hostActionsLocked(extID string) []search.Action {
	return append(slices.Clone(h.extActions[extID]), h.layoutActionsLocked(extID)...)
}

// layoutActionsLocked move an extension's cards along the strip where there is room, and hide them. They have no
// default shortcut; the user binds their own.
func (h *Host) layoutActionsLocked(extID string) []search.Action {
	var actions []search.Action
	place := slices.Index(h.order, extID)
	if place > 0 {
		actions = append(actions, h.moveAction("Move Left", extID, -1))
	}
	if place >= 0 && place < len(h.order)-1 {
		actions = append(actions, h.moveAction("Move Right", extID, 1))
	}
	return append(actions, search.Action{Title: "Hide Widgets", Dismiss: search.DismissNever, Run: func(search.Host) {
		h.deps.Layout.SetShown(extID, false)
		h.LayoutChanged()
	}})
}

func (h *Host) moveAction(title, extID string, delta int) search.Action {
	return search.Action{Title: title, Dismiss: search.DismissNever, Run: func(search.Host) {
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
	if h.imageRetryPending(ref) {
		return nil
	}
	h.loading[ref] = true
	safego.Go("widgets.image", func(ctx context.Context) {
		bitmap := h.deps.LoadImage(ctx, ref)
		h.deps.OnUI(func() { h.keepImage(ref, bitmap) })
	})
	return nil
}

func (h *Host) imageRetryPending(ref string) bool {
	failed, ok := h.imageFailures[ref]
	return ok && h.deps.Clock.Now().Before(failed.retryAt)
}

func (h *Host) keepImage(ref string, bitmap *ui.Bitmap) {
	h.mu.Lock()
	delete(h.loading, ref)
	if bitmap != nil {
		delete(h.imageFailures, ref)
		if len(h.images) >= maxImages {
			clear(h.images)
		}
		h.images[ref] = bitmap
	} else {
		failed, known := h.imageFailures[ref]
		if !known && len(h.imageFailures) >= maxImageFailures {
			var oldest string
			var earliest time.Time
			for key, entry := range h.imageFailures {
				if earliest.IsZero() || entry.retryAt.Before(earliest) {
					oldest, earliest = key, entry.retryAt
				}
			}
			delete(h.imageFailures, oldest)
		}
		failed.attempts++
		failed.retryAt = h.deps.Clock.Now().Add(imageRetryDelay(failed.attempts))
		h.imageFailures[ref] = failed
	}
	h.mu.Unlock()
	if bitmap != nil {
		h.bump()
	}
}

func imageRetryDelay(attempt int) time.Duration {
	delay := imageRetryBase
	for i := 1; i < attempt && delay < imageRetryMax; i++ {
		delay *= 2
	}
	if delay > imageRetryMax {
		return imageRetryMax
	}
	return delay
}

func imageAllowed(ref string) bool {
	if strings.HasPrefix(ref, "data:image/") {
		return true
	}
	parsed, err := url.Parse(ref)
	return err == nil && strings.EqualFold(parsed.Scheme, "https") && parsed.Host != ""
}
