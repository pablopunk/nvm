// Package widgetcard turns an extension's widgets into the cards the strip under the root search field draws, and
// reports how they lay out: which type each card is, what Validate refused, and which lines are cut. The strip and
// the extension builder share it, so the builder sees what the user will see.
package widgetcard

import (
	"strconv"

	"github.com/pablopunk/nvm/native/internal/design"
	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// Data is the card a valid widget draws, with every item of a list; the strip pages them. icon resolves a stat's icon
// name to the Lucide icon the card draws, "" for none; nil keeps the name. A media card's art is the caller's to
// decode and set, as it loads.
func Data(w api.Widget, icon func(name string) string) design.WidgetCardData {
	d := design.WidgetCardData{Tone: string(w.Accent)}
	switch {
	case w.Stat != nil:
		d.Kind, d.Value, d.Label, d.Detail, d.Icon = design.WidgetStat, w.Stat.Value, w.Stat.Label, w.Stat.Detail, w.Stat.Icon
		if icon != nil {
			d.Icon = icon(d.Icon)
		}
	case w.List != nil:
		d.Kind, d.Header, d.Empty = design.WidgetList, w.List.Header, w.List.Empty
		if w.List.Count > 0 {
			d.Count = strconv.Itoa(w.List.Count)
		}
		for _, item := range w.List.Items {
			d.Items = append(d.Items, design.WidgetCardItem{Title: item.Title, Badge: item.Badge, Tone: string(item.Color)})
		}
	case w.Gauge != nil:
		d.Kind = design.WidgetGauge
		for _, ring := range w.Gauge.Rings {
			d.Rings = append(d.Rings, design.WidgetCardRing{Value: ring.Value, Label: ring.Label, Tone: string(ring.Color), Fraction: float32(ring.Fraction)})
		}
	case w.Trend != nil:
		d.Kind, d.Label, d.Value, d.Detail, d.Points = design.WidgetTrend, w.Trend.Label, w.Trend.Value, w.Trend.Change, w.Trend.Points
	case w.Media != nil:
		d.Kind, d.Title, d.Subtitle, d.ArtSlot = design.WidgetMedia, w.Media.Title, w.Media.Subtitle, w.Media.Art != nil
		if w.Media.Progress != nil {
			d.Progress, d.HasProgress = float32(*w.Media.Progress), true
		}
	}
	return d
}

// Page is items' page page, counted from 0, as the strip shows it: WidgetPageRows at a time. It returns the bounds of
// the page in items and how many pages there are, at least 1.
func Page(items, page int) (from, to, pages int) {
	pages = max(1, (items+api.WidgetPageRows-1)/api.WidgetPageRows)
	page = min(max(page, 0), pages-1)
	from = min(page*api.WidgetPageRows, items)
	return from, min(from+api.WidgetPageRows, items), pages
}

// FirstPage is d with its list cut to the page the strip shows first.
func FirstPage(d design.WidgetCardData) design.WidgetCardData {
	return OnPage(d, 0)
}

// OnPage is d with its list cut to page page, counted from 0.
func OnPage(d design.WidgetCardData, page int) design.WidgetCardData {
	from, to, pages := Page(len(d.Items), page)
	d.Items, d.Page, d.Pages = d.Items[from:to], from/api.WidgetPageRows+1, pages
	return d
}
