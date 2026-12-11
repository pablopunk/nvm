package api

import (
	"errors"
	"fmt"
	"math"
)

// Widget limits keep a card glanceable: the strip shows a few cards side by side at one fixed height. Text longer than
// its line is cut at the end, so a long track name needs no trimming.
const (
	maxWidgetsPerExtension = 3
	// WidgetPageRows is how many rows of a list card fit under its header at once; the user flips its pages with ⌘⇧↑
	// and ⌘⇧↓.
	WidgetPageRows = 2
	maxWidgetRows  = 12
	maxWidgetRings = 2
	// maxWidgetChart bounds a sparkline's points: more than the card is wide adds nothing.
	maxWidgetChart = 120
)

// Widget is one glanceable card in the strip under the root search field, such as the weather, the track that plays
// or the next events of the day. The card shows the information itself, such as "17°" and "Overcast"; it is never a
// shortcut that says to open something, and its actions only do more. The host draws every card at the same height
// and in the same style; an extension says what a card shows, never how.
//
// A card is a headline (Title over Subtitle, Detail over DetailSubtitle at its end), a list (Rows under Header), one
// or two Rings, or a Chart beside a headline. Image, such as album art, sits at its start; Progress draws a thin bar.
// The user reaches cards with the keyboard: ↓ from the empty field, ← →, ↵ runs the first action, ⌘K lists them all.
type Widget struct {
	// ID is stable across renders, so the strip keeps a card in place when its content changes.
	ID string `json:"id"`
	// Title is the headline, such as "15°" or a track's name.
	Title    string `json:"title,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
	// Detail and DetailSubtitle are the trailing column, such as "Mostly Clear" over "H:15° L:7°". On a chart card
	// Detail is the change, such as "−2.91%".
	Detail         string `json:"detail,omitempty"`
	DetailSubtitle string `json:"detailSubtitle,omitempty"`
	// Icon is a Lucide icon name drawn beside Detail, or beside Title without a Detail.
	Icon  string `json:"icon,omitempty"`
	Image *Image `json:"image,omitempty"`
	// Header titles Rows, such as "Today 10 Dec". Without Rows it is a small caption over Title.
	Header string `json:"header,omitempty"`
	// Rows make a list card, such as the day's events: WidgetPageRows to a page, at most 12.
	Rows []WidgetRow `json:"rows,omitempty"`
	// Rings make a ring card of one or two stats, such as "9,982" Credits and "9%" Weekly.
	Rings []WidgetRing `json:"rings,omitempty"`
	// Chart makes a chart card: at least 2 numbers, oldest first, drawn as a sparkline, such as "S&P 500" (Header),
	// "7,046.57" (Title) and "−2.91%" (Detail).
	Chart []float64 `json:"chart,omitempty"`
	// Progress is a fraction from 0 to 1, such as the time played of a track. Nil draws no bar.
	Progress *float64 `json:"progress,omitempty"`
	// Accent tints the icon, the progress bar, the rings and the chart.
	Accent Color `json:"accent,omitempty"`
	// Actions are what the card does, such as "Play/Pause" and "Next Track": a click or ↵ runs the first.
	Actions []Action `json:"actions,omitempty"`
	// Action is a single action, as Actions with one; when both are set it comes first.
	Action *Action `json:"action,omitempty"`
}

// WidgetRow is one line of a list card, such as an event: its title, and an accessory at its end such as a time.
type WidgetRow struct {
	Title     string `json:"title"`
	Accessory string `json:"accessory,omitempty"`
	// Color is the dot before the title, such as an event's calendar color. Empty draws no dot.
	Color Color `json:"color,omitempty"`
	// Action runs when the row is clicked, or with ⌘ and its number on the page, such as joining that meeting.
	Action *Action `json:"action,omitempty"`
}

// WidgetRing is one stat of a ring card: a short Value, such as "9,982", over Label, such as "Credits", beside a ring
// filled to Fraction, from 0 to 1, such as 9,982 of 16,000.
type WidgetRing struct {
	Value    string  `json:"value"`
	Label    string  `json:"label,omitempty"`
	Fraction float64 `json:"fraction"`
	// Color tints the ring; empty uses the card's Accent.
	Color Color `json:"color,omitempty"`
}

// Fraction returns a Progress value, clamped to 0..1.
func Fraction(value float64) *float64 {
	value = min(max(value, 0), 1)
	return &value
}

// CardActions are the card's actions in order, the first being what a click and ↵ run: Action, then Actions.
func (w Widget) CardActions() []Action {
	if w.Action == nil {
		return w.Actions
	}
	return append([]Action{*w.Action}, w.Actions...)
}

// ValidateWidgets checks one extension's cards: at most maxWidgetsPerExtension, each with a unique id and content.
func ValidateWidgets(widgets []Widget) error {
	if len(widgets) > maxWidgetsPerExtension {
		return fmt.Errorf("an extension shows at most %d widgets", maxWidgetsPerExtension)
	}
	seen := map[string]bool{}
	for _, widget := range widgets {
		if err := widget.Validate(); err != nil {
			return err
		}
		if seen[widget.ID] {
			return fmt.Errorf("widget id %q is used twice", widget.ID)
		}
		seen[widget.ID] = true
	}
	return nil
}

// Validate checks that the card has an id, one shape with something to show, and valid actions.
func (w Widget) Validate() error {
	if w.ID == "" {
		return errors.New("widget needs an id")
	}
	if w.Title == "" && w.Header == "" && len(w.Rows) == 0 && len(w.Rings) == 0 {
		return fmt.Errorf("widget %q needs a title, a header, rows or rings", w.ID)
	}
	if shapes(w) > 1 {
		return fmt.Errorf("widget %q has one of rows, rings or a chart", w.ID)
	}
	if err := w.validateRows(); err != nil {
		return err
	}
	if err := w.validateRings(); err != nil {
		return err
	}
	if err := w.validateChart(); err != nil {
		return err
	}
	if w.Progress != nil && (*w.Progress < 0 || *w.Progress > 1) {
		return fmt.Errorf("widget %q progress must be between 0 and 1", w.ID)
	}
	for _, action := range w.CardActions() {
		if err := action.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func shapes(w Widget) int {
	n := 0
	for _, has := range []bool{len(w.Rows) > 0, len(w.Rings) > 0, len(w.Chart) > 0} {
		if has {
			n++
		}
	}
	return n
}

func (w Widget) validateRows() error {
	if len(w.Rows) > maxWidgetRows {
		return fmt.Errorf("widget %q shows at most %d rows", w.ID, maxWidgetRows)
	}
	for _, row := range w.Rows {
		if row.Title == "" {
			return fmt.Errorf("widget %q has a row without a title", w.ID)
		}
		if row.Action != nil {
			if err := row.Action.Validate(); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w Widget) validateRings() error {
	if len(w.Rings) > maxWidgetRings {
		return fmt.Errorf("widget %q shows at most %d rings", w.ID, maxWidgetRings)
	}
	for _, ring := range w.Rings {
		if ring.Value == "" {
			return fmt.Errorf("widget %q has a ring without a value", w.ID)
		}
		if math.IsNaN(ring.Fraction) || ring.Fraction < 0 || ring.Fraction > 1 {
			return fmt.Errorf("widget %q ring fraction must be between 0 and 1", w.ID)
		}
	}
	return nil
}

func (w Widget) validateChart() error {
	if len(w.Chart) == 0 {
		return nil
	}
	if len(w.Chart) < 2 || len(w.Chart) > maxWidgetChart {
		return fmt.Errorf("widget %q chart has from 2 to %d numbers", w.ID, maxWidgetChart)
	}
	for _, value := range w.Chart {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("widget %q chart has a number that is not finite", w.ID)
		}
	}
	return nil
}
