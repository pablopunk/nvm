package design

import (
	"bytes"
	"fmt"
	"image/png"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// WidgetStripWidth is the width the strip of cards lays out in: the palette's width.
const WidgetStripWidth = 720

// widgetStripHeight is the height of the strip with its inset on every side.
const widgetStripHeight = WidgetCardHeight + 2*Inset

// WidgetStrip lays cards side by side, sharing the width equally, as the strip under the root search field shows them.
func WidgetStrip(cards []WidgetCardData) {
	ui.Row().Style(s.Gap(Inset)).Children(func() {
		for _, card := range cards {
			WidgetCard(card)
		}
	})
}

// WidgetTextFit is one line of a card that does not show whole: which card, which slot (such as "item 1 title"), and
// how many of its characters show.
type WidgetTextFit struct {
	Card  int
	Slot  string
	Shown int
	Total int
}

// widgetSlot is one line of text a card shows, with the font it is drawn in.
type widgetSlot struct {
	name string
	text string
	font widgetFont
}

// FitWidgetStrip lays cards out offscreen as the strip draws them in the palette, and returns each line that is cut,
// with how many of its characters still show. The cards' lists show the page they hold.
func FitWidgetStrip(cards []WidgetCardData) []WidgetTextFit {
	slots := make([][]widgetSlot, len(cards))
	for i, card := range cards {
		slots[i] = widgetSlots(card)
	}
	type shaped struct{ width, ellipsis float32 }
	widths := make([][]shaped, len(cards))
	indexAt := make([][]func(float32) int, len(cards))
	view := func() {
		c := ui.Current()
		for i := range slots {
			widths[i] = make([]shaped, len(slots[i]))
			indexAt[i] = make([]func(float32) int, len(slots[i]))
			for j, slot := range slots[i] {
				layout := c.ShapeText(slot.text, slot.font.attr(), 0)
				widths[i][j] = shaped{width: layout.Width, ellipsis: c.ShapeText("…", slot.font.attr(), 0).Width}
				indexAt[i][j] = func(x float32) int { return layout.IndexAt(x, 0) }
			}
		}
		widgetStripFrame(cards)
	}
	tt := ui.NewTester(view, WidgetStripWidth, widgetStripHeight)
	tt.Frame()
	var fits []WidgetTextFit
	for i := range slots {
		for j, slot := range slots[i] {
			rect, ok := tt.Find(slot.text)
			total := utf8.RuneCountInString(slot.text)
			if !ok || widths[i][j].width <= rect.W+0.5 {
				continue
			}
			shown := min(total, max(0, indexAt[i][j](rect.W-widths[i][j].ellipsis)))
			fits = append(fits, WidgetTextFit{Card: i, Slot: slot.name, Shown: shown, Total: total})
		}
	}
	return fits
}

// RenderWidgetStrip draws cards offscreen as the strip shows them, at scale, in the dark or the light appearance, and
// returns the frame as PNG. It is the renderer the design goldens use.
func RenderWidgetStrip(cards []WidgetCardData, dark bool, scale float32) ([]byte, error) {
	tt := ui.NewTesterWith(func() { widgetStripFrame(cards) }, WidgetStripWidth, widgetStripHeight, ui.TesterOptions{Dark: dark})
	tt.SetScale(scale)
	tt.Frame()
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, tt.Image()); err != nil {
		return nil, fmt.Errorf("encode the widget strip: %w", err)
	}
	return encoded.Bytes(), nil
}

// widgetStripFrame is the strip on the pane with the inset the palette gives it.
func widgetStripFrame(cards []WidgetCardData) {
	Pane(func() {
		ui.Column().Style(s.Padding(Inset)).Children(func() { WidgetStrip(cards) })
	})
}

// widgetSlots are the lines a card shows, named as a report names them.
func widgetSlots(d WidgetCardData) []widgetSlot {
	var slots []widgetSlot
	add := func(name, text string, font widgetFont) {
		if text != "" {
			slots = append(slots, widgetSlot{name: name, text: text, font: font})
		}
	}
	switch d.Kind {
	case WidgetStat:
		add("value", d.Value, fontStatValue)
		add("label", d.Label, fontStatLabel)
		add("detail", d.Detail, fontStatDetail)
	case WidgetList:
		add("header", d.Header, fontListHeader)
		if len(d.Items) == 0 {
			add("empty text", d.Empty, fontListEmpty)
		}
		for i, item := range d.Items {
			add(fmt.Sprintf("item %d title", i+1), item.Title, fontItemTitle)
			add(fmt.Sprintf("item %d badge", i+1), item.Badge, fontItemBadge)
		}
	case WidgetGauge:
		valueFont := fontRingValue
		if len(d.Rings) == 1 {
			valueFont = fontLoneRingValue
		}
		for i, ring := range d.Rings {
			add(fmt.Sprintf("ring %d value", i+1), ring.Value, valueFont)
			add(fmt.Sprintf("ring %d label", i+1), ring.Label, fontRingLabel)
		}
	case WidgetTrend:
		add("label", d.Label, fontTrendLabel)
		add("value", d.Value, fontTrendValue)
		add("change", d.Detail, fontTrendChange)
	case WidgetMedia:
		add("title", d.Title, fontMediaTitle)
		add("subtitle", d.Subtitle, fontMediaSubtitle)
	}
	return slots
}
