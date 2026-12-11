package api

import (
	"errors"
	"fmt"
)

// Widget limits keep a card glanceable: the strip shows a few cards side by side at one fixed height. Text longer than
// its line is cut at the end, so a long track name needs no trimming.
const (
	maxWidgetsPerExtension = 3
	maxWidgetRows          = 3
)

// Widget is one glanceable card in the strip under the root search field, such as the weather, the track that plays
// or the next events of the day. The card shows the information itself, such as "17°" and "Overcast"; it is never a
// shortcut that says to open something, and its Action only opens more. The host draws every card at the same height
// and in the same style; an extension says what a card shows, never how.
//
// A card shows either a headline (Title over Subtitle, with Detail over DetailSubtitle at its end) or, with Rows, a
// short list under Header. Image, such as album art, sits at the card's start; Progress draws a thin bar under it.
type Widget struct {
	// ID is stable across renders, so the strip keeps a card in place when its content changes.
	ID string `json:"id"`
	// Title is the headline, such as "15°" or a track's name.
	Title    string `json:"title,omitempty"`
	Subtitle string `json:"subtitle,omitempty"`
	// Detail and DetailSubtitle are the trailing column, such as "Mostly Clear" over "H:15° L:7°".
	Detail         string `json:"detail,omitempty"`
	DetailSubtitle string `json:"detailSubtitle,omitempty"`
	// Icon is a Lucide icon name drawn beside Detail, or beside Title without a Detail.
	Icon  string `json:"icon,omitempty"`
	Image *Image `json:"image,omitempty"`
	// Header titles Rows, such as "Today 10 Dec". Without Rows it is a small caption over Title.
	Header string      `json:"header,omitempty"`
	Rows   []WidgetRow `json:"rows,omitempty"`
	// Progress is a fraction from 0 to 1, such as the time played of a track. Nil draws no bar.
	Progress *float64 `json:"progress,omitempty"`
	// Accent tints the icon and the progress bar.
	Accent Color `json:"accent,omitempty"`
	// Action runs when the card is clicked, or chosen with the keyboard and Enter.
	Action *Action `json:"action,omitempty"`
}

// WidgetRow is one line of a list card, such as an event: its title, and an accessory at its end such as a time.
type WidgetRow struct {
	Title     string `json:"title"`
	Accessory string `json:"accessory,omitempty"`
	// Color is the dot before the title, such as an event's calendar color. Empty draws no dot.
	Color Color `json:"color,omitempty"`
}

// Fraction returns a Progress value, clamped to 0..1.
func Fraction(value float64) *float64 {
	value = min(max(value, 0), 1)
	return &value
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

// Validate checks that the card has an id, something to show and a valid action.
func (w Widget) Validate() error {
	if w.ID == "" {
		return errors.New("widget needs an id")
	}
	if w.Title == "" && w.Header == "" && len(w.Rows) == 0 {
		return fmt.Errorf("widget %q needs a title, a header or rows", w.ID)
	}
	if len(w.Rows) > maxWidgetRows {
		return fmt.Errorf("widget %q shows at most %d rows", w.ID, maxWidgetRows)
	}
	for _, row := range w.Rows {
		if row.Title == "" {
			return fmt.Errorf("widget %q has a row without a title", w.ID)
		}
	}
	if w.Progress != nil && (*w.Progress < 0 || *w.Progress > 1) {
		return fmt.Errorf("widget %q progress must be between 0 and 1", w.ID)
	}
	if w.Action != nil {
		return w.Action.Validate()
	}
	return nil
}
