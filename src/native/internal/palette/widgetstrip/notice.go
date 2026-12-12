package widgetstrip

import (
	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/widgetcard"
	"github.com/pablopunk/nvm/native/internal/palette"
	"github.com/pablopunk/nvm/native/internal/search"
)

// Notice keys start with NUL, which manifest IDs cannot contain.
const noticeKeyPrefix = "\x00needs-update:"

type widgetRefusal struct {
	reason, title, icon string
}

// noticeLocked is the host's card for an extension whose render it refused: the extension's icon and title, that the
// widget needs updating, and Tweak with AI, which opens the extension's own chat with a message that names the refusal
// and asks for the cards to be rewritten. The extension's layout actions follow, so it can still be moved or hidden.
func (h *Host) noticeLocked(extID string, refusal widgetRefusal) palette.WidgetCard {
	cached := h.mapped[extID]
	if len(cached) == 0 {
		tweak := search.Action{Title: "Tweak with AI", Disabled: "The AI builder is not ready"}
		if h.deps.Tweak != nil {
			tweak = h.deps.Tweak(extID, widgetcard.UpdateRequest(refusal.reason))
			tweak.Title = "Tweak with AI"
		}
		cached = []mappedActions{{card: []search.Action{tweak}}}
		h.mapped[extID] = cached
	}
	card := design.WidgetCardData{Kind: design.WidgetNotice, Icon: refusal.icon, Title: refusal.title, Label: design.WidgetNeedsUpdate, Tone: "yellow"}
	return palette.WidgetCard{Key: noticeKeyPrefix + extID, Card: card, Actions: cached[0].card, HostActions: h.layoutActionsLocked(extID)}
}
