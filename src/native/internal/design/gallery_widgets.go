package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// galleryWidgets shows the widget card shapes of the root's strip in their states: a headline, a focused list on its
// second page with ⌘ held, two ring stats, and a focused chart.
func galleryWidgets() {
	Section("WidgetCard: headline, and a focused list on page 2 with its row numbers")
	galleryStrip(
		WidgetCardData{Title: "15°", Subtitle: "Fixture City", Detail: "Mostly Clear", DetailSubtitle: "H:15° L:7°", Icon: "cloud-sun", Tone: "yellow"},
		WidgetCardData{Header: "This week", Focused: true, ShowNumbers: true, Page: 2, Pages: 2, Rows: []WidgetCardRow{
			{Title: "Planning", Accessory: "15:00", Tone: "teal", OnClick: func() {}},
			{Title: "Retro", Accessory: "17:00", Tone: "teal"},
		}},
	)
	Section("WidgetCard: two ring stats, and a focused chart")
	galleryStrip(
		WidgetCardData{Tone: "purple", Rings: []WidgetCardRing{{Value: "9,982", Label: "Credits", Fraction: 0.62}, {Value: "9%", Label: "Weekly", Fraction: 0.09, Tone: "green"}}},
		WidgetCardData{Header: "S&P 500", Title: "7,046.57", Detail: "−2.91%", Tone: "red", Focused: true,
			Chart: []float64{7258, 7241, 7266, 7230, 7202, 7188, 7150, 7171, 7120, 7098, 7046.57}},
	)
}

// galleryStrip lays cards side by side as the strip under the search field does.
func galleryStrip(cards ...WidgetCardData) {
	ui.Row().Style(s.Gap(Inset)).Children(func() {
		for _, card := range cards {
			WidgetCard(card)
		}
	})
}
