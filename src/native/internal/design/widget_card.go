package design

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// WidgetCardHeight is the height of every card of the root's widget strip, so cards of any type line up. It fits a
// list card's header and three items, so a list of pull requests shows three to a page rather than two.
const WidgetCardHeight = 84

// WidgetStripCards is how many cards fit side by side in the strip; they share its width.
const WidgetStripCards = 3

const (
	// cardPad is the inset on every side of a card, so art, text and the ring sit the same distance from its edge.
	cardPad = 10
	// widgetContentHeight is the height inside a card's padding: the side of a media card's art.
	widgetContentHeight = WidgetCardHeight - 2*cardPad
	// widgetTitleMinWidth is the width a list item's title always keeps, whatever sits beside it.
	widgetTitleMinWidth = 72
	// widgetBadgeMaxWidth caps a list item's badge column, so the title gets the rest of the line.
	widgetBadgeMaxWidth = 60
)

// WidgetKind is the type of a card; each has its own layout, which the host owns.
type WidgetKind int

const (
	WidgetStat WidgetKind = iota
	WidgetList
	WidgetGauge
	WidgetTrend
	WidgetMedia
	// WidgetNotice is the host's own card for an extension whose cards it refused: Icon and Title name the extension,
	// Label says what is wrong. An extension never draws one.
	WidgetNotice
)

// WidgetWidestShare is the largest share of the strip a card kind asks for; see share.
const WidgetWidestShare = 2

// share is how much of the strip's width a card of kind k takes beside others: a stat says one value and needs
// little, a list or media card reads lines of text and takes twice as much. Lists and media cards ask for the
// widest share, so a card is narrowest when every other place holds one of them.
func (k WidgetKind) share() float32 {
	switch k {
	case WidgetStat:
		return 1
	case WidgetGauge, WidgetTrend, WidgetNotice:
		return 1.5
	default:
		return WidgetWidestShare
	}
}

// WidgetCardData is what one card shows. Kind picks the layout and the fields it reads:
//   - Stat: Icon and Value large, Label under it, Detail under that.
//   - List: Header with Count and the page beside it, then Items; Empty when there are none.
//   - Gauge: one or two Rings.
//   - Trend: Label, Value and Detail (the change) beside a sparkline of Points.
//   - Media: Image beside Title over Subtitle, and a bar at Progress when HasProgress is set. ArtSlot keeps the art's
//     place while Image loads, so the text is laid out as it will be once the art shows.
//   - Notice: Icon and Title of the extension, Label under them.
//
// Tone names the tint of the icon, rings, sparkline and bar. Focused rings the card that has the keyboard.
// ShowNumbers draws, on the items that have an action, the number that runs it with ⌘ in place of the dot. Page and
// Pages, counted from 1, show which page of a longer list Items is. Stale marks cards whose last render failed, so they
// show what they showed before.
type WidgetCardData struct {
	Kind          WidgetKind
	Icon          string
	Value, Label  string
	Detail        string
	Header, Count string
	Items         []WidgetCardItem
	Empty         string
	Rings         []WidgetCardRing
	Points        []float64
	Title         string
	Subtitle      string
	Image         *ui.Bitmap
	ArtSlot       bool
	Progress      float32
	HasProgress   bool
	Tone          string
	Focused       bool
	ShowNumbers   bool
	Stale         bool
	Page, Pages   int
	OnClick       func()
	// OnSecondaryClick opens the card's action menu, as a right-click on a row does.
	OnSecondaryClick func()
	textWidths       map[string]float32
	measureText      func(slot, text string, font widgetFont, elem ui.Element)
}

// WidgetCardItem is one line of a list card: a dot in the named tone, a title, and a short badge such as "#375".
// OnClick, when set, is the item's own action.
type WidgetCardItem struct {
	Title, Badge, Tone string
	OnClick            func()
}

// WidgetCard draws one card of the strip under the root search field: a lens plate that takes its kind's share of
// the strip's width, ringed while it has the keyboard.
func WidgetCard(d WidgetCardData) {
	k := Tokens()
	card := ui.Row().Style(s.Grow(d.Kind.share()), s.Basis(0), s.MinWidth(0), s.Height(WidgetCardHeight), s.Gap(10), s.Align(s.Center),
		s.Padding(cardPad), s.Radius(ControlRadius), s.Overflow(s.Clip), s.Hover(s.Background(k.Interactive)))
	if d.OnClick != nil {
		card.OnClick(d.OnClick)
	}
	if d.OnSecondaryClick != nil {
		card = OnSecondaryPress(card, d.OnSecondaryClick)
	}
	card = Lens(card, k)
	if d.Focused {
		// The ring's extra pixel comes out of the padding, so focus never takes width from the text the builder measured.
		card = card.Style(s.Background(k.Selected), s.BorderWidth(2), s.BorderColor(k.Focus), s.Padding(cardPad-1))
	}
	card.Children(func() {
		switch d.Kind {
		case WidgetList:
			widgetList(d, k)
		case WidgetGauge:
			widgetGauge(d, k)
		case WidgetTrend:
			widgetTrend(d, k)
		case WidgetMedia:
			widgetMedia(d, k)
		case WidgetNotice:
			widgetNotice(d, k)
		default:
			widgetStat(d, k)
		}
		if d.Stale && d.Kind != WidgetList {
			widgetStaleMark(k)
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

// widgetFont is the size and weight of one kind of card text. The cards and the fit report share them, so the report
// measures what the strip draws.
type widgetFont struct {
	size   float32
	weight s.Weight
}

func (f widgetFont) attr() s.Attr { return s.Of(s.FontSize(f.size), s.FontWeight(f.weight)) }

var (
	fontStatValue     = widgetFont{22, 600}
	fontStatLabel     = widgetFont{12, 500}
	fontStatDetail    = widgetFont{11, 400}
	fontListHeader    = widgetFont{11, 600}
	fontItemTitle     = widgetFont{12, 500}
	fontItemBadge     = widgetFont{11, 400}
	fontItemNumber    = widgetFont{10, 700}
	fontListEmpty     = widgetFont{12, 400}
	fontRingValue     = widgetFont{13, 600}
	fontLoneRingValue = widgetFont{20, 600}
	fontRingLabel     = widgetFont{11, 400}
	fontTrendLabel    = widgetFont{11, 500}
	fontTrendValue    = widgetFont{20, 600}
	fontTrendChange   = widgetFont{12, 600}
	fontMediaTitle    = widgetFont{13, 600}
	fontMediaSubtitle = widgetFont{12, 400}
)

// textSlot draws a named slot and optionally records its element for the fit report.
func (d WidgetCardData) textSlot(slot, text string, font widgetFont, color s.Color) ui.Element {
	elem := ui.Text(text).Style(font.attr(), s.TextColor(color), s.SingleLine(true))
	if width, ok := d.textWidths[slot]; ok {
		// MaxWidth keeps a growing slot, such as the list header, from drawing wider than the report measured it.
		elem = elem.Style(s.Width(width), s.MaxWidth(width))
	}
	if d.measureText != nil {
		d.measureText(slot, text, font, elem)
	}
	return elem
}

func (d WidgetCardData) line(slot, text string, font widgetFont, color s.Color) ui.Element {
	return d.textSlot(slot, text, font, color).Style(s.MinWidth(0))
}

// widgetStat is the stat card: the icon and the large value, the quieter label under them and the quietest detail
// under that, so the value reads first. Each line has the card's whole width, so nothing beside a line can starve it.
func widgetStat(d WidgetCardData, k *TokenSet) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1), s.Justify(s.Center)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center), s.MinWidth(0)).Children(func() {
			if d.Icon != "" {
				ui.Icon(Icon(d.Icon)).Style(s.FontSize(18), s.TextColor(widgetTint(d.Tone, k)), s.NoShrink(true))
			}
			d.line("value", d.Value, fontStatValue, k.Strong)
		})
		d.line("label", d.Label, fontStatLabel, k.Secondary)
		if d.Detail != "" {
			d.line("detail", d.Detail, fontStatDetail, k.Muted)
		}
	})
}

// widgetMedia is the media card: the art at its start, the title over the subtitle, and the bar of the time played.
func widgetMedia(d WidgetCardData, k *TokenSet) {
	if d.Image != nil {
		ui.Image(d.Image).Fit(ui.Cover).Style(s.Width(widgetContentHeight), s.Height(widgetContentHeight), s.Radius(KeyRadius),
			s.Overflow(s.Clip), s.NoShrink(true))
	} else if d.ArtSlot {
		ui.Box().Style(s.Width(widgetContentHeight), s.Height(widgetContentHeight), s.Radius(KeyRadius), s.Background(k.Fill),
			s.NoShrink(true))
	}
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3), s.Justify(s.Center)).Children(func() {
		d.line("title", d.Title, fontMediaTitle, k.Strong)
		if d.Subtitle != "" {
			d.line("subtitle", d.Subtitle, fontMediaSubtitle, k.Secondary)
		}
		if d.HasProgress {
			ui.Box().Style(s.Height(3))
			widgetProgress(d.Progress, widgetTint(d.Tone, k), k)
		}
	})
}

// widgetProgress is a thin track with its filled fraction.
func widgetProgress(fraction float32, fill s.Color, k *TokenSet) {
	fraction = min(max(fraction, 0), 1)
	ui.Box().Style(s.Height(3)).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, k.Fill, r.H/2)
		if fraction > 0 {
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: max(r.H, r.W*fraction), H: r.H}, fill, r.H/2)
		}
	})
}

// widgetStaleMark is the small mark in a card's top corner that says its last render failed, so it shows what it
// showed before. A list shows it at the end of its header instead, where the corner holds its page.
func widgetStaleMark(k *TokenSet) {
	ui.Icon(Icon("circle-alert")).Label("Stale").Style(s.Position(s.Absolute), s.Top(6), s.Right(8), s.FontSize(11),
		s.TextColor(k.Muted))
}

func widgetInlineStaleMark(k *TokenSet) {
	ui.Icon(Icon("circle-alert")).Label("Stale").Style(s.FontSize(11), s.TextColor(k.Muted), s.NoShrink(true))
}
