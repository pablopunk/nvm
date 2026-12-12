package design

import (
	"fmt"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const widgetDotSize = 6

// widgetNumberInset is how far into the card's padding an item's number sits when the item has no dot.
const widgetNumberInset = 9

// widgetList is the list card: the header, always shown, with the count and the page beside it, then a line per item
// with its dot (or, while ⌘ is held, the number that runs its action), its title and its badge. The badge column is
// capped and the title keeps a minimum width, so a badge never starves the title; the title is what shrinks to fit.
func widgetList(d WidgetCardData, k *TokenSet) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3), s.Justify(s.Center)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
			d.line("header", d.Header, fontListHeader, k.Muted).Style(s.Grow(1))
			if d.Count != "" {
				d.textSlot("count", d.Count, widgetFont{10, 700}, k.Secondary).Style(s.NoShrink(true),
					s.Padding(0, 5), s.Radius(KeyRadius), s.Background(k.Fill))
			}
			if d.Pages > 1 {
				ui.Text(fmt.Sprintf("%d/%d", d.Page, d.Pages)).Style(s.FontSize(10), s.TextColor(k.Muted), s.SingleLine(true), s.NoShrink(true))
			}
			if d.Stale {
				widgetInlineStaleMark(k)
			}
		})
		if len(d.Items) == 0 && d.Empty != "" {
			d.line("empty text", d.Empty, fontListEmpty, k.Secondary)
		}
		for i, item := range d.Items {
			widgetListItem(d, i, item, k)
		}
	})
}

func widgetListItem(d WidgetCardData, i int, item WidgetCardItem, k *TokenSet) {
	line := ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0))
	if item.OnClick != nil {
		line.OnClick(item.OnClick)
	}
	line.Children(func() {
		numbered := d.ShowNumbers && item.OnClick != nil
		switch {
		case item.Tone != "" && numbered:
			ui.Text(strconv.Itoa(i+1)).Style(fontItemNumber.attr(), s.TextColor(k.Strong), s.Width(widgetDotSize), s.NoShrink(true))
		case item.Tone != "":
			ui.Box().Style(s.Width(widgetDotSize), s.Height(widgetDotSize), s.Radius(widgetDotSize/2), s.Background(widgetTint(item.Tone, k)), s.NoShrink(true))
		case numbered:
			// Without a dot the number sits in the card's padding, so the title stays in line with the header and keeps
			// the width the builder measured.
			ui.Text(strconv.Itoa(i+1)).Style(fontItemNumber.attr(), s.TextColor(k.Strong), s.Position(s.Absolute), s.Left(-widgetNumberInset))
		}
		d.line(fmt.Sprintf("item %d title", i+1), item.Title, fontItemTitle, k.Strong).Style(s.Grow(1), s.MinWidth(widgetTitleMinWidth))
		if item.Badge != "" {
			d.textSlot(fmt.Sprintf("item %d badge", i+1), item.Badge, fontItemBadge, k.Secondary).Style(s.NoShrink(true),
				s.MaxWidth(widgetBadgeMaxWidth))
		}
	})
}
