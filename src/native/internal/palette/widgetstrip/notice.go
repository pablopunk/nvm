package widgetstrip

import (
	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/widgetcard"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// noticeID names the host's card among an extension's own, which never have an id with a NUL.
const noticeID = "\x00needs-update"

// noticeLocked is the host's card for an extension whose render it refused: the extension's icon and title, that the
// widget needs updating, and Tweak with AI, which opens the extension's own chat with a message that names the refusal
// and asks for the cards to be rewritten. The extension's layout actions follow, so it can still be moved or hidden.
func (h *Host) noticeLocked(extID, reason string) palette.WidgetCard {
	icon, title := "", extID
	if source := h.deps.Source(); source != nil {
		icon, title = h.iconOf(extID, source.Icon(extID)), source.Title(extID)
	}
	cached := h.mapped[extID]
	if len(cached) == 0 {
		tweak := search.Action{Title: "Tweak with AI", Disabled: "The AI builder is not ready"}
		if h.deps.Tweak != nil {
			tweak = h.deps.Tweak(extID, widgetcard.UpdateRequest(reason))
			tweak.Title = "Tweak with AI"
		}
		cached = []mappedActions{{card: []search.Action{tweak}}}
		h.mapped[extID] = cached
	}
	card := design.WidgetCardData{Kind: design.WidgetNotice, Icon: icon, Title: title, Label: design.WidgetNeedsUpdate, Tone: "yellow"}
	return palette.WidgetCard{Key: cardKey(extID, noticeID), Card: card, Actions: cached[0].card, HostActions: h.layoutActionsLocked(extID)}
}
