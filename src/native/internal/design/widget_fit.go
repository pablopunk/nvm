package design

import (
	"bytes"
	"fmt"
	"image/png"
	"slices"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// WidgetStripWidth is the width the strip of cards lays out in: the palette's width.
const WidgetStripWidth = 720

// widgetStripHeight is the height of the strip with its inset on every side.
const widgetStripHeight = WidgetCardHeight + 2*Inset

// WidgetStrip lays cards side by side, each taking its kind's share of the width, as the strip under the root search field shows them.
func WidgetStrip(cards []WidgetCardData) {
	ui.Row().Style(s.Gap(Inset)).Children(func() {
		for _, card := range cards {
			WidgetCard(card)
		}
	})
}

// WidgetTextFit is one line of a card: which card, which slot (such as "item 1 title"), and
// how many of its characters show.
type WidgetTextFit struct {
	Card  int
	Slot  string
	Shown int
	Total int
	width float32
}

// FitWidgetStrip measures each named text slot at its actual laid-out width.
func FitWidgetStrip(cards []WidgetCardData) []WidgetTextFit {
	cards = slices.Clone(cards)
	var measurements []func() WidgetTextFit
	tt := ui.NewTester(func() {
		measurements = nil
		c := ui.Current()
		for i := range cards {
			cards[i].measureText = func(slot, text string, font widgetFont, elem ui.Element) {
				if text == "" {
					return
				}
				measurements = append(measurements, func() WidgetTextFit {
					width := elem.Bounds().W
					shown := 0
					if width > 0 {
						layout := c.ShapeText(text, s.Of(font.attr(), s.SingleLine(true)), width)
						if len(layout.Lines) != 0 {
							shown = layout.Lines[0].End
						}
					}
					return WidgetTextFit{Card: i, Slot: slot, Shown: shown, Total: utf8.RuneCountInString(text), width: width}
				})
			}
		}
		widgetStripFrame(cards)
	}, WidgetStripWidth, widgetStripHeight)
	tt.Frame()
	fits := make([]WidgetTextFit, 0, len(measurements))
	for _, measure := range measurements {
		fits = append(fits, measure())
	}
	return fits
}

// KeepWidgetTextWidths gives redacted cards the same slot widths as the originals.
func KeepWidgetTextWidths(cards []WidgetCardData, fits []WidgetTextFit) {
	for _, fit := range fits {
		card := &cards[fit.Card]
		if card.textWidths == nil {
			card.textWidths = map[string]float32{}
		}
		card.textWidths[fit.Slot] = fit.width
	}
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
