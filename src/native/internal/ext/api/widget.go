package api

// Widget limits keep a card glanceable: the strip shows up to three cards side by side at one fixed height, and the
// host lays each one out. Short slots, such as a Value or a Badge, have a length limit that Validate enforces, so they
// never crowd out a title; titles and labels may be long, and the host cuts them at their end.
const (
	maxWidgetsPerExtension = 3
	// WidgetPageRows is how many items of a list card show at once; the user flips its pages with ⌘⇧↑ and ⌘⇧↓.
	WidgetPageRows = 3
	maxWidgetItems = 12
	maxWidgetRings = 2
	// maxWidgetPoints bounds a sparkline's points: more than the card is wide adds nothing.
	maxWidgetPoints = 120
)

// Widget is one glanceable card in the strip under the root search field, such as the weather, the track that plays
// or the open pull requests. The card shows the information itself, such as "17°" and "Overcast"; it is never a
// shortcut that says to open something, and its actions only do more.
//
// A card is exactly one type: set one of Stat, List, Gauge, Trend or Media. Choose by the data:
//   - Stat: one number or short reading with a label, such as the weather or an unread count.
//   - List: items under a header, such as pull requests, tasks or the day's events.
//   - Gauge: one or two used-of-limit readings drawn as rings, such as a quota.
//   - Trend: a number over time drawn as a sparkline, such as a price.
//   - Media: what plays now, with its art and progress.
//
// The host owns the layout: every card has the same height and style, short slots have length limits, and long text is
// cut at its end. An extension says what a card shows, never how. The user reaches cards with the keyboard: ↓ from
// the empty field, ← →, ↵ runs the first action, ⌘K lists them all.
type Widget struct {
	// ID is stable across renders, so the strip keeps a card in place when its content changes. It must not contain control characters.
	ID    string     `json:"id"`
	Stat  *StatCard  `json:"stat,omitempty"`
	List  *ListCard  `json:"list,omitempty"`
	Gauge *GaugeCard `json:"gauge,omitempty"`
	Trend *TrendCard `json:"trend,omitempty"`
	Media *MediaCard `json:"media,omitempty"`
	// Accent tints the card's icon, rings, sparkline and progress bar.
	Accent Color `json:"accent,omitempty"`
	// Actions are what the card does, such as "Play/Pause" and "Next Track": a click or ↵ runs the first, and ⌘K lists
	// them all.
	Actions []Action `json:"actions,omitempty"`
}

// StatCard is one reading: Value large, such as "17°" (at most 8 characters), over Label, one line, such as "Overcast
// in Valencia", and Detail under it, such as "H20 L6" (at most 14 characters). Icon is a Lucide name drawn beside
// Value, such as "cloud-sun".
type StatCard struct {
	Value  string `json:"value"`
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
	Icon   string `json:"icon,omitempty"`
}

// ListCard is items under a Header, such as "Open PRs" (required, at most 24 characters). Count, when above 0, shows
// beside the header, such as the number of open pull requests when Items holds only the first ones. Empty is what the
// card says when Items is empty, such as "No open pull requests". The card shows WidgetPageRows items at a time, at
// most 12 in all.
type ListCard struct {
	Header string     `json:"header"`
	Count  int        `json:"count,omitempty"`
	Items  []ListItem `json:"items,omitempty"`
	Empty  string     `json:"empty,omitempty"`
}

// ListItem is one line of a list card: Title, such as a pull request's title, and an optional Badge at its end, such as
// "#375" or "10:00" (at most 8 characters; put anything longer in Title). Color is a dot before the title, such as an
// event's calendar color. Action runs when the item is clicked, or with ⌘ and its number on the page.
type ListItem struct {
	Title  string  `json:"title"`
	Badge  string  `json:"badge,omitempty"`
	Color  Color   `json:"color,omitempty"`
	Action *Action `json:"action,omitempty"`
}

// GaugeCard is one or two Rings side by side, such as "9,982" Credits and "9%" Weekly.
type GaugeCard struct {
	Rings []GaugeRing `json:"rings"`
}

// GaugeRing is a ring filled to Fraction, from 0 to 1, beside Value, such as "9,982" (at most 6 characters), over
// Label, such as "Credits". Color tints the ring; empty uses the card's Accent.
type GaugeRing struct {
	Value    string  `json:"value"`
	Label    string  `json:"label,omitempty"`
	Fraction float64 `json:"fraction"`
	Color    Color   `json:"color,omitempty"`
}

// TrendCard is a number over time: Label, such as "S&P 500", over Value, such as "7,046.57" (at most 10 characters),
// and Change, such as "−2.91%" (at most 8 characters), beside a sparkline of Points, from 2 to 120 numbers, oldest
// first.
type TrendCard struct {
	Label  string    `json:"label"`
	Value  string    `json:"value"`
	Change string    `json:"change,omitempty"`
	Points []float64 `json:"points"`
}

// MediaCard is what plays now: Title, such as a track's name, over Subtitle, such as its artist, beside Art, such as
// the album cover. Progress, from 0 to 1, draws a thin bar of the time played; nil draws none.
type MediaCard struct {
	Title    string   `json:"title"`
	Subtitle string   `json:"subtitle,omitempty"`
	Art      *Image   `json:"art,omitempty"`
	Progress *float64 `json:"progress,omitempty"`
}

// WidgetKind names a card's type, as Kind reports it and error messages name it.
type WidgetKind string

const (
	WidgetStat  WidgetKind = "stat"
	WidgetList  WidgetKind = "list"
	WidgetGauge WidgetKind = "gauge"
	WidgetTrend WidgetKind = "trend"
	WidgetMedia WidgetKind = "media"
)

// Kind is the card's type, or "" when it sets none or more than one (Validate refuses both).
func (w Widget) Kind() WidgetKind {
	kinds := w.kinds()
	if len(kinds) != 1 {
		return ""
	}
	return kinds[0]
}

func (w Widget) kinds() []WidgetKind {
	var kinds []WidgetKind
	for kind, set := range map[WidgetKind]bool{WidgetStat: w.Stat != nil, WidgetList: w.List != nil, WidgetGauge: w.Gauge != nil,
		WidgetTrend: w.Trend != nil, WidgetMedia: w.Media != nil} {
		if set {
			kinds = append(kinds, kind)
		}
	}
	return kinds
}

// Fraction returns a Progress value, clamped to 0..1.
func Fraction(value float64) *float64 {
	value = min(max(value, 0), 1)
	return &value
}
