package design

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// galleryWidgets shows every widget card type at its realistic best and at its worst: each short slot at its limit,
// a long title beside the widest badge, an empty list, and a card whose last render failed.
func galleryWidgets() {
	Section("A strip as it opens: two lists beside a stat, each taking its kind's share of the width")
	galleryStrip(
		WidgetCardData{Kind: WidgetList, Header: "Open PRs by me", Count: "16", Page: 1, Pages: 6, Items: []WidgetCardItem{
			{Title: "Start macOS dictation from the menu bar", Badge: "#411", OnClick: func() {}},
			{Title: "Keep every dictation until it is transcribed", Badge: "#410", OnClick: func() {}},
			{Title: "Ask AI about what I'm looking at", Badge: "#405", OnClick: func() {}},
		}},
		WidgetCardData{Kind: WidgetList, Header: "Issues on my repos", Count: "20", Page: 1, Pages: 7, Items: []WidgetCardItem{
			{Title: "Hyprland: \"No shortcut\" after reload", Badge: "#375", OnClick: func() {}},
			{Title: "A view's run action closes the palette", Badge: "#370", OnClick: func() {}},
			{Title: "Root search drops a result", Badge: "#369", OnClick: func() {}},
		}},
		WidgetCardData{Kind: WidgetStat, Icon: "sun", Value: "8°", Label: "Mainly clear", Detail: "H 17° L 6°", Tone: "yellow"},
	)
	Section("Stat: best, at its limits, and stale after a failed render")
	galleryStrip(
		WidgetCardData{Kind: WidgetStat, Icon: "cloud-sun", Value: "17°", Label: "Overcast in Valencia", Detail: "H20 L6", Tone: "yellow"},
		WidgetCardData{Kind: WidgetStat, Icon: "mail", Value: "1,234.5k", Label: "Unread messages across every inbox and folder", Detail: "+12,345 today", Tone: "blue"},
		WidgetCardData{Kind: WidgetStat, Icon: "git-pull-request", Value: "3", Label: "Reviews requested", Detail: "gh signed out", Tone: "red", Stale: true},
	)
	Section("List: page 1 of 2 with a count and stale, a long title beside the widest badge with ⌘ held, and empty")
	galleryStrip(
		WidgetCardData{Kind: WidgetList, Header: "Open PRs", Count: "4", Page: 1, Pages: 2, Stale: true, Items: []WidgetCardItem{
			{Title: "Fix the widget strip", Badge: "#375", Tone: "green"},
			{Title: "Hyprland: new rules", Badge: "#371", Tone: "green"},
			{Title: "Bump MyGo", Badge: "#368", Tone: "yellow"},
		}},
		WidgetCardData{Kind: WidgetList, Header: "Pull requests waiting on review in all repositories", Count: "12", Page: 2, Pages: 4,
			Focused: true, ShowNumbers: true, Items: []WidgetCardItem{
				{Title: "Make the extension builder render every widget it writes and report what was cut", Badge: "#1234567", OnClick: func() {}},
				{Title: "WWWWWWWWWWWWWWWWWWWWWWWWWWWWWWWW", Badge: "WWWWWWWW", OnClick: func() {}},
				{Title: "x", Badge: "10:00", Tone: "teal"},
			}},
		WidgetCardData{Kind: WidgetList, Header: "Open PRs", Empty: "No open pull requests"},
	)
	Section("Gauge: one ring, two rings with one empty, and two full rings at their limits")
	galleryStrip(
		WidgetCardData{Kind: WidgetGauge, Tone: "purple", Rings: []WidgetCardRing{{Value: "62%", Label: "Monthly credits", Fraction: 0.62}}},
		WidgetCardData{Kind: WidgetGauge, Tone: "purple", Rings: []WidgetCardRing{{Value: "9,982", Label: "Credits", Fraction: 0.62}, {Value: "0%", Label: "Weekly", Fraction: 0, Tone: "green"}}},
		WidgetCardData{Kind: WidgetGauge, Tone: "orange", Rings: []WidgetCardRing{{Value: "16,000", Label: "Credits left of the monthly allowance", Fraction: 1}, {Value: "100.0%", Label: "Weekly limit reached", Fraction: 1}}},
	)
	Section("Trend: best and at its limits; Media: best")
	galleryStrip(
		WidgetCardData{Kind: WidgetTrend, Label: "S&P 500", Value: "7,046.57", Detail: "−2.91%", Tone: "red",
			Points: []float64{7258, 7241, 7266, 7230, 7202, 7188, 7150, 7171, 7120, 7098, 7046.57}},
		WidgetCardData{Kind: WidgetTrend, Label: "Bitcoin to US dollar on every exchange", Value: "$104,233.9", Detail: "+12.34%", Tone: "green",
			Points: []float64{1, 1, 1, 1, 1, 1}},
		WidgetCardData{Kind: WidgetMedia, Title: "Teardrop", Subtitle: "Massive Attack", Image: galleryArt(), Progress: 0.4, HasProgress: true, Tone: "green"},
	)
	Section("Media: at its limits, without art, and focused")
	galleryStrip(
		WidgetCardData{Kind: WidgetMedia, Title: strings.Repeat("A very long track title that the card cuts ", 3), Subtitle: "An artist whose name is longer than the card",
			Image: galleryArt(), Progress: 1, HasProgress: true, Tone: "blue"},
		WidgetCardData{Kind: WidgetMedia, Title: "Episode 214: Glanceable", Subtitle: "A podcast", Progress: 0.1, HasProgress: true},
		WidgetCardData{Kind: WidgetMedia, Title: "Paused", Subtitle: "Nothing plays", Image: galleryArt(), Focused: true},
	)
	Section("Notice: the host's card for refused cards, with a long title, and focused")
	galleryStrip(
		WidgetCardData{Kind: WidgetNotice, Icon: "git-pull-request", Title: "PR reviews", Label: WidgetNeedsUpdate, Tone: "yellow"},
		WidgetCardData{Kind: WidgetNotice, Icon: "cloud-sun", Title: "Weather for every city I have ever lived in", Label: WidgetNeedsUpdate, Tone: "yellow"},
		WidgetCardData{Kind: WidgetNotice, Title: "Inbox", Label: WidgetNeedsUpdate, Tone: "yellow", Focused: true},
	)
}

// galleryStrip lays cards side by side as the strip under the search field does.
func galleryStrip(cards ...WidgetCardData) { WidgetStrip(cards) }

// galleryArt is a fixed picture for the media cards: a diagonal blend, so a golden shows the art's crop and corners.
var galleryArt = sync.OnceValue(func() *ui.Bitmap {
	const side = 64
	art := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := range side {
		for x := range side {
			t := uint8((x + y) * 255 / (2 * side))
			art.SetRGBA(x, y, color.RGBA{R: 200 - t/2, G: 90 + t/3, B: 120 + t/2, A: 255})
		}
	}
	var encoded bytes.Buffer
	_ = png.Encode(&encoded, art)
	bitmap, _ := ui.DecodeBitmap(encoded.Bytes())
	return bitmap
})
