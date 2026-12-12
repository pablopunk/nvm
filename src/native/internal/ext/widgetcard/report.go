package widgetcard

import (
	"fmt"
	"slices"
	"strings"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// staleNote says what the strip shows while the extension's cards cannot render.
const staleNote = "Until a render succeeds, the strip keeps the cards it showed before, marked stale, or shows no card."

// stripNote says how the report measures: the strip is shared by every extension's cards, so each is measured at the
// narrowest width it can get, beside the widest kinds and marked stale, and what fits here fits whatever else shows.
var stripNote = fmt.Sprintf("The strip shows at most %d cards from all extensions, in the user's order; a stat takes the "+
	"narrowest share of its width, a gauge, trend or notice more, and a list or media card the most. Each card below is "+
	"measured at its narrowest: the other places of the strip holding lists, with the mark a failed refresh adds beside a "+
	"list's header, and with the numbers ⌘ shows before list items, so a line that fits here fits whatever shares the strip:", design.WidgetStripCards)

// Preview is one render of an extension's widgets as the strip would show it: Text, a layout report any model reads,
// and Cards, the cards to draw when the render is valid.
type Preview struct {
	Text  string
	Cards []design.WidgetCardData
}

// Failed reports a runtime failure without including diagnostics from the extension.
func Failed() Preview {
	return Preview{Text: "Widgets could not render after the install. " + staleNote + " Check the runtime or show Cache().Stale when a fetch fails."}
}

// Refused reports a host-generated validation reason.
func Refused(reason string) Preview {
	return Preview{Text: "The strip refused the widgets: " + reason + ". The strip shows the “needs updating” card."}
}

// Of is the preview of widgets one render returned. It says what Validate refuses, the type of each card and which
// lines the strip cuts, measured as the strip lays them out at the palette's width. It names slots and counts
// characters and returns cards with masked text.
func Of(widgets []api.Widget) Preview {
	if err := api.ValidateWidgets(widgets); err != nil {
		return Refused(err.Error())
	}
	if len(widgets) == 0 {
		return Preview{Text: "Widgets ran once after the install and returned no cards, so the strip shows none."}
	}
	cards := make([]design.WidgetCardData, len(widgets))
	for i, widget := range widgets {
		cards[i] = FirstPage(Data(widget, nil))
	}
	fits := fitInAFullStrip(cards)
	every := append(slices.Clone(fits), laterPageFits(widgets, cards)...)
	lines := []string{fmt.Sprintf("Widgets ran once after the install and returned %d valid card(s). %s", len(widgets), stripNote)}
	for i, widget := range widgets {
		lines = append(lines, cardLine(i, widget, every))
		cards[i] = maskCard(cards[i])
	}
	design.KeepWidgetTextWidths(cards, fits)
	return Preview{Text: strings.Join(lines, "\n"), Cards: cards}
}

// fitInAFullStrip measures each card at the narrowest width the strip can give it: alone with its extension, every
// other place holding a list, the widest kind, and drawn atItsNarrowest. Its own
// siblings are not kept beside it, as the strip may show only some of them. A line the report says fits then fits
// whatever shares the strip and whether the card's last render failed.
func fitInAFullStrip(cards []design.WidgetCardData) []design.WidgetTextFit {
	var fits []design.WidgetTextFit
	for i, card := range cards {
		strip := []design.WidgetCardData{atItsNarrowest(card)}
		for len(strip) < design.WidgetStripCards {
			strip = append(strip, design.WidgetCardData{Kind: design.WidgetList})
		}
		for _, fit := range design.FitWidgetStrip(strip) {
			if fit.Card == 0 {
				fit.Card = i
				fits = append(fits, fit)
			}
		}
	}
	return fits
}

// atItsNarrowest is card as it draws with the least room for its text: marked stale, as after a failed refresh, and
// focused with ⌘ held, every list item showing the number that runs it in place of its dot.
func atItsNarrowest(card design.WidgetCardData) design.WidgetCardData {
	card.Stale, card.Focused, card.ShowNumbers = true, true, true
	card.Items = slices.Clone(card.Items)
	for i := range card.Items {
		card.Items[i].OnClick = func() {}
	}
	return card
}

// laterPageFits measures the items on each list's later pages, as the strip lays a page out when it is flipped to,
// and names each by its place in the whole list.
func laterPageFits(widgets []api.Widget, firstPages []design.WidgetCardData) []design.WidgetTextFit {
	var fits []design.WidgetTextFit
	for page := 1; ; page++ {
		paged, more := slices.Clone(firstPages), false
		for i, widget := range widgets {
			if widget.List != nil && page < firstPages[i].Pages {
				paged[i], more = OnPage(Data(widget, nil), page), true
			}
		}
		if !more {
			return fits
		}
		for _, fit := range fitInAFullStrip(paged) {
			var n int
			var part string
			if widgets[fit.Card].List == nil || page >= firstPages[fit.Card].Pages {
				continue
			}
			if _, err := fmt.Sscanf(fit.Slot, "item %d %s", &n, &part); err == nil {
				fit.Slot = fmt.Sprintf("item %d %s", page*api.WidgetPageRows+n, part)
				fits = append(fits, fit)
			}
		}
	}
}

// cardLine reports card i: its type, its pages, and each slot the card cuts, so the model reads only what needs a fix.
func cardLine(i int, widget api.Widget, fits []design.WidgetTextFit) string {
	line := fmt.Sprintf("- card %d is a %s", i+1, widget.Kind())
	if widget.List != nil {
		_, _, pages := Page(len(widget.List.Items), 0)
		line += fmt.Sprintf(" of %d item(s), %d to a page (%d page(s))", len(widget.List.Items), api.WidgetPageRows, pages)
	}
	var slots []string
	clipped := false
	for _, fit := range fits {
		if fit.Card == i && fit.Shown < fit.Total {
			slots = append(slots, fmt.Sprintf("%s shows %d of %d characters", fit.Slot, fit.Shown, fit.Total))
			clipped = true
		}
	}
	if len(slots) != 0 {
		line += ". " + strings.Join(slots, ", ")
	}
	if clipped {
		return line + ". Shorten what is cut, or move detail to a slot that has room."
	}
	return line + "; everything fits."
}

// UpdateRequest is the message the host's card for refused widgets puts in the extension's own AI chat: what the host
// refused, and what to change so the cards show again.
func UpdateRequest(reason string) string {
	return "The strip refused this extension's widgets: " + reason + "\n\nRewrite Widgets so every card is one of the card " +
		"types (Stat, List, Gauge, Trend or Media) and each slot is within its limit, then fix what write_extension's widget " +
		"report says is refused or cut."
}
