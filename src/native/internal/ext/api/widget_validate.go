package api

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

// Slot limits, in characters. A short slot sits beside a title or under a large number, so the host caps it rather than
// let it crowd them; a line of text, such as a title, only has a bound on its size.
const (
	maxStatValue   = 8
	maxStatDetail  = 14
	maxListHeader  = 24
	maxListBadge   = 8
	maxGaugeValue  = 6
	maxTrendValue  = 10
	maxTrendChange = 8
	maxWidgetLine  = 200
)

// ValidateWidgets checks one extension's cards: at most maxWidgetsPerExtension, each with a unique id, one type and
// slots within their limits.
func ValidateWidgets(widgets []Widget) error {
	if len(widgets) > maxWidgetsPerExtension {
		return fmt.Errorf("an extension shows at most %d widgets; return the %d that matter most", maxWidgetsPerExtension, maxWidgetsPerExtension)
	}
	seen := map[string]bool{}
	for _, widget := range widgets {
		if err := widget.Validate(); err != nil {
			return err
		}
		if seen[widget.ID] {
			return fmt.Errorf("widget id %q is used twice; give each card its own id", widget.ID)
		}
		seen[widget.ID] = true
	}
	return nil
}

// Validate checks that the card has an id, exactly one type, slots within their limits and valid actions. Its error
// says how to fix the card.
func (w Widget) Validate() error {
	if w.ID == "" {
		return errors.New("widget needs an id, such as \"weather\"")
	}
	kinds := w.kinds()
	switch {
	case len(kinds) == 0:
		return fmt.Errorf("widget %q has no type: set one of Stat, List, Gauge, Trend or Media", w.ID)
	case len(kinds) > 1:
		names := make([]string, len(kinds))
		for i, kind := range kinds {
			names[i] = string(kind)
		}
		slices.Sort(names)
		return fmt.Errorf("widget %q sets %s: a card is exactly one type, so make one card of each", w.ID, strings.Join(names, " and "))
	}
	var err error
	switch kinds[0] {
	case WidgetStat:
		err = w.Stat.validate()
	case WidgetList:
		err = w.List.validate()
	case WidgetGauge:
		err = w.Gauge.validate()
	case WidgetTrend:
		err = w.Trend.validate()
	case WidgetMedia:
		err = w.Media.validate()
	}
	if err != nil {
		return fmt.Errorf("widget %q: %w", w.ID, err)
	}
	for _, action := range w.Actions {
		if err := action.Validate(); err != nil {
			return fmt.Errorf("widget %q action %q: %w", w.ID, action.Title, err)
		}
	}
	return nil
}

func (c *StatCard) validate() error {
	return firstError(
		required("Stat Value", c.Value, `such as "17°"`),
		short("Stat Value", c.Value, maxStatValue, `such as "17°" or "1.2k"; put words in Label`),
		required("Stat Label", c.Label, `such as "Overcast in Valencia"`),
		line("Stat Label", c.Label),
		short("Stat Detail", c.Detail, maxStatDetail, `such as "H20 L6"; put the rest in Label`),
	)
}

func (c *ListCard) validate() error {
	if err := firstError(
		required("List Header", c.Header, `such as "Open PRs"`),
		short("List Header", c.Header, maxListHeader, `such as "Open PRs"`),
		line("List Empty", c.Empty),
	); err != nil {
		return err
	}
	if c.Count < 0 {
		return fmt.Errorf("%s is below 0; leave it 0 to hide it", "List Count")
	}
	if len(c.Items) > maxWidgetItems {
		return fmt.Errorf("%s has %d items, more than %d: return the first %d and set Count to the total", "List", len(c.Items), maxWidgetItems, maxWidgetItems)
	}
	for i, item := range c.Items {
		if err := item.validate(); err != nil {
			return fmt.Errorf("item %d: %w", i+1, err)
		}
	}
	return nil
}

func (item ListItem) validate() error {
	if err := firstError(
		required("Title", item.Title, `such as the pull request's title`),
		line("Title", item.Title),
	); err != nil {
		return err
	}
	if n := utf8.RuneCountInString(item.Badge); n > maxListBadge {
		return fmt.Errorf("%s %q is over %d characters: keep a short id such as \"#375\" or \"10:00\" and put the rest in Title", "Badge", item.Badge, maxListBadge)
	}
	if item.Action != nil {
		if err := item.Action.Validate(); err != nil {
			return fmt.Errorf("action %q: %w", item.Action.Title, err)
		}
	}
	return nil
}

func (c *GaugeCard) validate() error {
	if len(c.Rings) == 0 || len(c.Rings) > maxWidgetRings {
		return fmt.Errorf("%s has %d rings: show 1 or %d, and make another card for more", "Gauge", len(c.Rings), maxWidgetRings)
	}
	for i, ring := range c.Rings {
		if ring.Value == "" {
			return fmt.Errorf(`ring %d needs a Value, such as "9%%"`, i+1)
		}
		if err := firstError(
			short(fmt.Sprintf("ring %d Value", i+1), ring.Value, maxGaugeValue, `such as "9,982" or "62%"; put words in Label`),
			line(fmt.Sprintf("ring %d Label", i+1), ring.Label),
		); err != nil {
			return err
		}
		if math.IsNaN(ring.Fraction) || ring.Fraction < 0 || ring.Fraction > 1 {
			return fmt.Errorf("ring %d Fraction is %v: it is used over limit, from 0 to 1, such as 9982.0/16000", i+1, ring.Fraction)
		}
	}
	return nil
}

func (c *TrendCard) validate() error {
	if err := firstError(
		required("Trend Label", c.Label, `such as "S&P 500"`),
		line("Trend Label", c.Label),
		required("Trend Value", c.Value, `such as "7,046.57"`),
		short("Trend Value", c.Value, maxTrendValue, `such as "7,046.57" or "$104k"`),
		short("Trend Change", c.Change, maxTrendChange, `such as "−2.91%"`),
	); err != nil {
		return err
	}
	if len(c.Points) < 2 || len(c.Points) > maxWidgetPoints {
		return fmt.Errorf("%s has %d Points: give from 2 to %d numbers, oldest first", "Trend", len(c.Points), maxWidgetPoints)
	}
	for _, value := range c.Points {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("%s has a number that is not finite; leave that point out", "Trend Points")
		}
	}
	return nil
}

func (c *MediaCard) validate() error {
	if err := firstError(
		required("Media Title", c.Title, `such as the track's name`),
		line("Media Title", c.Title),
		line("Media Subtitle", c.Subtitle),
	); err != nil {
		return err
	}
	if c.Progress != nil && (math.IsNaN(*c.Progress) || *c.Progress < 0 || *c.Progress > 1) {
		return fmt.Errorf("%s must be from 0 to 1; use api.Fraction(played / length)", "Media Progress")
	}
	return nil
}

// short refuses a short slot over limit characters, with an example of what fits.
func short(slot, value string, limit int, example string) error {
	if n := utf8.RuneCountInString(value); n > limit {
		return fmt.Errorf("%s %q is over %d characters: keep it short, %s", slot, value, limit, example)
	}
	return nil
}

// line refuses a line of text over maxWidgetLine characters, which no card shows whole.
func line(slot, value string) error {
	if n := utf8.RuneCountInString(value); n > maxWidgetLine {
		return fmt.Errorf("%s is %d characters; a card shows one line, so keep it under %d", slot, n, maxWidgetLine)
	}
	return nil
}

func required(slot, value, example string) error {
	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("%s is empty: set it, %s", slot, example)
	}
	return nil
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
