package design

import (
	"fmt"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// WidgetCardHeight is the height of every card of the root's widget strip, so cards of any kind line up.
const WidgetCardHeight = 64

// WidgetCardRows is how many rows of a list card fit its height under its header: a longer list shows a page of them
// at a time.
const WidgetCardRows = 2

// widgetArtSize is the side of a card's picture, such as album art: the card's height less its padding.
const widgetArtSize = WidgetCardHeight - 2*cardPadY

const (
	cardPadX = 12
	cardPadY = 10
)

// WidgetCardData is what one card shows: a headline (Title over Subtitle, Detail over DetailSubtitle at its end), a
// short list of Rows under Header, one or two Rings, or a Chart beside a headline. Image sits at the start; Progress,
// from 0 to 1, draws a bar at the bottom when HasProgress is set. Tone names the tint of the icon, the bar, the rings
// and the chart.
//
// Focused rings the card that has the keyboard. ShowNumbers draws, on the rows that have an action, the number that
// runs it with ⌘ in place of the dot. Page and Pages, counted from 1, show which page of a longer list Rows is.
type WidgetCardData struct {
	Title, Subtitle        string
	Detail, DetailSubtitle string
	Icon                   string
	Image                  *ui.Bitmap
	Header                 string
	Rows                   []WidgetCardRow
	Rings                  []WidgetCardRing
	Chart                  []float32
	Progress               float32
	HasProgress            bool
	Tone                   string
	Focused                bool
	ShowNumbers            bool
	Page, Pages            int
	OnClick                func()
}

// WidgetCardRow is one line of a list card: a dot in the named tone, a title, and an accessory such as a time.
// OnClick, when set, is the row's own action.
type WidgetCardRow struct {
	Title, Accessory, Tone string
	OnClick                func()
}

// WidgetCard draws one card of the strip under the root search field: a lens plate that grows to share the strip's
// width with its siblings, ringed while it has the keyboard.
func WidgetCard(d WidgetCardData) {
	k := Tokens()
	card := ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Height(WidgetCardHeight), s.Gap(10), s.Align(s.Center),
		s.Padding(cardPadY, cardPadX), s.Radius(ControlRadius), s.Overflow(s.Clip), s.Hover(s.Background(k.Interactive)))
	if d.OnClick != nil {
		card.OnClick(d.OnClick)
	}
	card = Lens(card, k)
	if d.Focused {
		card = card.Style(s.Background(k.Selected), s.BorderWidth(2), s.BorderColor(k.Focus))
	}
	card.Children(func() {
		if d.Image != nil {
			ui.Image(d.Image).Fit(ui.Cover).Style(s.Width(widgetArtSize), s.Height(widgetArtSize), s.Radius(8), s.Overflow(s.Clip))
		}
		switch {
		case len(d.Rows) > 0:
			widgetList(d, k)
		case len(d.Rings) > 0:
			widgetRings(d, k)
		case len(d.Chart) > 1:
			widgetChart(d, k)
		default:
			widgetHeadline(d, k)
		}
	})
}

// widgetTint is the card's tone color, or the secondary ink without a tone.
func widgetTint(tone string, k *TokenSet) s.Color {
	if col, ok := k.Tones[tone]; ok {
		return col
	}
	return k.Secondary
}

// widgetHeadline is the headline card: the header as a caption, the big title and its line on the left, the detail
// column on the right, and the progress bar under both.
func widgetHeadline(d WidgetCardData, k *TokenSet) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4), s.Justify(s.Center)).Children(func() {
		if d.Header != "" {
			ui.Text(d.Header).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(k.Muted), s.SingleLine(true), s.MinWidth(0))
		}
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				titleSize := float32(13)
				switch {
				case d.Image == nil && d.Header != "":
					titleSize = 17
				case d.Image == nil:
					titleSize = 22
				}
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					if d.Icon != "" && d.Detail == "" {
						ui.Icon(Icon(d.Icon)).Style(s.FontSize(14), s.TextColor(widgetTint(d.Tone, k)))
					}
					ui.Text(d.Title).Style(s.FontSize(titleSize), s.FontWeight(600), s.TextColor(k.Strong), s.SingleLine(true), s.MinWidth(0))
				})
				if d.Subtitle != "" {
					ui.Text(d.Subtitle).Style(s.FontSize(12), s.TextColor(k.Secondary), s.SingleLine(true), s.MinWidth(0))
				}
			})
			if d.Detail != "" || d.DetailSubtitle != "" {
				ui.Column().Style(s.Gap(2), s.Align(s.End), s.NoShrink(true)).Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						if d.Icon != "" {
							ui.Icon(Icon(d.Icon)).Style(s.FontSize(14), s.TextColor(widgetTint(d.Tone, k)))
						}
						ui.Text(d.Detail).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(k.Strong), s.SingleLine(true))
					})
					if d.DetailSubtitle != "" {
						ui.Text(d.DetailSubtitle).Style(s.FontSize(11), s.TextColor(k.Secondary), s.SingleLine(true))
					}
				})
			}
		})
		if d.HasProgress {
			widgetProgress(d.Progress, widgetTint(d.Tone, k), k)
		}
	})
}

// widgetProgress is a thin track with its filled fraction.
func widgetProgress(fraction float32, fill s.Color, k *TokenSet) {
	fraction = min(max(fraction, 0), 1)
	ui.Row().Style(s.Height(3), s.Radius(2), s.Background(k.Fill), s.Overflow(s.Clip)).Children(func() {
		ui.Box().Style(s.Grow(fraction), s.Background(fill))
		ui.Box().Style(s.Grow(1 - fraction))
	})
}

// widgetList is the list card: a small header with the page it shows, then a line per row with its dot (or, while ⌘
// is held, the number that runs its action), title and accessory.
func widgetList(d WidgetCardData, k *TokenSet) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3), s.Justify(s.Center)).Children(func() {
		if d.Header != "" || d.Pages > 1 {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(d.Header).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(k.Muted), s.SingleLine(true), s.MinWidth(0), s.Grow(1))
				if d.Pages > 1 {
					ui.Text(fmt.Sprintf("%d/%d", d.Page, d.Pages)).Style(s.FontSize(10), s.TextColor(k.Muted), s.SingleLine(true), s.NoShrink(true))
				}
			})
		}
		for i, row := range d.Rows {
			line := ui.Row().Style(s.Gap(6), s.Align(s.Center))
			if row.OnClick != nil {
				line.OnClick(row.OnClick)
			}
			line.Children(func() {
				switch {
				case d.ShowNumbers && row.OnClick != nil:
					ui.Text(strconv.Itoa(i+1)).Style(s.FontSize(10), s.FontWeight(700), s.TextColor(k.Strong), s.Width(6), s.NoShrink(true))
				case row.Tone != "":
					ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(widgetTint(row.Tone, k)), s.NoShrink(true))
				}
				ui.Text(row.Title).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(k.Strong), s.SingleLine(true), s.MinWidth(0), s.Grow(1))
				if row.Accessory != "" {
					ui.Text(row.Accessory).Style(s.FontSize(11), s.TextColor(k.Secondary), s.SingleLine(true), s.NoShrink(true))
				}
			})
		}
	})
}
