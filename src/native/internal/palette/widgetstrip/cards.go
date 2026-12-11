package widgetstrip

import (
	"context"
	"net/url"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// maxCards is how many cards fit side by side in the palette.
const maxCards = 3

// maxImages caps the decoded pictures kept, such as the album art of the last tracks.
const maxImages = 16

// cards are the strip's cards in the user's order, at most the strip's width of them.
func (h *Host) cards() []design.WidgetCardData {
	h.mu.Lock()
	defer h.mu.Unlock()
	var cards []design.WidgetCardData
	for _, id := range h.order {
		for _, widget := range h.byExt[id] {
			cards = append(cards, h.cardLocked(id, widget))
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

func (h *Host) cardLocked(extID string, widget api.Widget) design.WidgetCardData {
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
	if widget.Action != nil {
		action := *widget.Action
		card.OnClick = func() { h.run(extID, action) }
	}
	return card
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
