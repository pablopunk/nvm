package api

import (
	"math"
	"strings"
	"testing"
)

func list(items ...ListItem) *ListCard { return &ListCard{Header: "Open PRs", Items: items} }

func TestValidateWidgetsRefusesCardsTheStripCannotDraw(t *testing.T) {
	stat := &StatCard{Value: "17°", Label: "Overcast"}
	cases := map[string]struct {
		widgets []Widget
		want    string
	}{
		"notice id":     {[]Widget{{ID: "\x00needs-update", Stat: stat}}, "ID contains a control character"},
		"other control": {[]Widget{{ID: "line\nfeed", Stat: stat}}, "ID contains a control character"},
		"no id":         {[]Widget{{Stat: stat}}, "needs an id"},
		"no type":       {[]Widget{{ID: "a"}}, "has no type: set one of Stat, List, Gauge, Trend or Media"},
		"two types":     {[]Widget{{ID: "a", Stat: stat, List: list()}}, `sets list and stat: a card is exactly one type`},
		"twice":         {[]Widget{{ID: "a", Stat: stat}, {ID: "a", Stat: stat}}, "used twice"},
		"too many":      {[]Widget{{ID: "a", Stat: stat}, {ID: "b", Stat: stat}, {ID: "c", Stat: stat}, {ID: "d", Stat: stat}}, "at most 3 widgets"},
		"long value":    {[]Widget{{ID: "a", Stat: &StatCard{Value: "123456789", Label: "x"}}}, "Stat Value is over 8 characters"},
		"no label":      {[]Widget{{ID: "a", Stat: &StatCard{Value: "17°"}}}, "Stat Label is empty"},
		"long detail":   {[]Widget{{ID: "a", Stat: &StatCard{Value: "17°", Label: "x", Detail: "High 20 Low 6 today"}}}, "Stat Detail"},
		"no header":     {[]Widget{{ID: "a", List: &ListCard{}}}, "List Header is empty"},
		"item title":    {[]Widget{{ID: "a", List: list(ListItem{Badge: "16:30"})}}, "item 1: Title is empty"},
		"many items":    {[]Widget{{ID: "a", List: list(make([]ListItem, 13)...)}}, "more than 12: return the first 12 and set Count"},
		"item action":   {[]Widget{{ID: "a", List: list(ListItem{Title: "1", Action: &Action{Kind: ActionRun}})}}, "ref"},
		"many rings":    {[]Widget{{ID: "a", Gauge: &GaugeCard{Rings: []GaugeRing{{Value: "1"}, {Value: "2"}, {Value: "3"}}}}}, "Gauge has 3 rings"},
		"no rings":      {[]Widget{{ID: "a", Gauge: &GaugeCard{}}}, "Gauge has 0 rings"},
		"ring value":    {[]Widget{{ID: "a", Gauge: &GaugeCard{Rings: []GaugeRing{{Label: "Credits", Fraction: 0.5}}}}}, "ring 1 needs a Value"},
		"ring range":    {[]Widget{{ID: "a", Gauge: &GaugeCard{Rings: []GaugeRing{{Value: "9%", Fraction: 1.5}}}}}, "ring 1 Fraction must be from 0 to 1"},
		"short trend":   {[]Widget{{ID: "a", Trend: &TrendCard{Label: "S&P 500", Value: "7,046.57", Points: []float64{1}}}}, "Trend has 1 Points"},
		"nan trend":     {[]Widget{{ID: "a", Trend: &TrendCard{Label: "S&P 500", Value: "7,046.57", Points: []float64{1, math.NaN()}}}}, "not finite"},
		"long change":   {[]Widget{{ID: "a", Trend: &TrendCard{Label: "S&P", Value: "1", Change: "−2.91% today", Points: []float64{1, 2}}}}, "Trend Change"},
		"media title":   {[]Widget{{ID: "a", Media: &MediaCard{Subtitle: "Artist"}}}, "Media Title is empty"},
		"bad progress":  {[]Widget{{ID: "a", Media: &MediaCard{Title: "x", Progress: new(float64(2))}}}, "Media Progress must be from 0 to 1"},
		"bad action":    {[]Widget{{ID: "a", Stat: stat, Actions: []Action{{Kind: ActionRun}}}}, "ref"},
		"long line":     {[]Widget{{ID: "a", Media: &MediaCard{Title: strings.Repeat("x", 201)}}}, "keep it under 200"},
	}
	for name, tc := range cases {
		err := ValidateWidgets(tc.widgets)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error %v, want %q", name, err, tc.want)
		}
	}
}

// TestValidateTeachesTheFixForALongBadge pins the message a model reads when it puts a repository in a badge: the
// live PR widget did, and the title was squeezed to nothing.
func TestValidateTeachesTheFixForALongBadge(t *testing.T) {
	w := Widget{ID: "prs", List: list(ListItem{Title: "Fix the strip", Badge: "#1"}, ListItem{Title: "Rename", Badge: "pablopunk/nvm #375"})}
	want := `item 2: Badge is over 8 characters: keep it short, such as "#375" or "10:00"; put the rest in Title`
	if err := w.Validate(); err == nil || err.Error() != want {
		t.Fatalf("error = %v\nwant  %s", err, want)
	}
}

func TestValidateAcceptsEveryTypeAtItsLimits(t *testing.T) {
	open := OpenURL("Open", "https://example.com")
	ok := []Widget{
		{ID: "stat", Stat: &StatCard{Value: "12345678", Label: strings.Repeat("l", 200), Detail: "H:20° L:6° now", Icon: "cloud-sun"}, Actions: []Action{open}},
		{ID: "list", List: &ListCard{Header: "Open pull requests today", Count: 40, Items: append(make([]ListItem, 0, 12),
			ListItem{Title: "Busy", Badge: "#1234567", Action: &open})}},
		{ID: "gauge", Gauge: &GaugeCard{Rings: []GaugeRing{{Value: "9,982", Label: "Credits", Fraction: 0.62}, {Value: "9%", Label: "Weekly", Fraction: 0.09}}}},
	}
	if err := ValidateWidgets(ok); err != nil {
		t.Fatalf("valid cards refused: %v", err)
	}
	more := []Widget{
		{ID: "trend", Trend: &TrendCard{Label: "S&P 500", Value: "$7,046.57", Change: "−2.91%", Points: []float64{7210, 7180, 7046.57}}},
		{ID: "media", Media: &MediaCard{Title: "Track", Subtitle: "Artist", Progress: Fraction(1.4)}},
		{ID: "empty", List: &ListCard{Header: "Open PRs", Empty: "No open pull requests"}},
	}
	if err := ValidateWidgets(more); err != nil {
		t.Fatalf("valid cards refused: %v", err)
	}
	if *more[1].Media.Progress != 1 {
		t.Fatalf("Fraction did not clamp: %v", *more[1].Media.Progress)
	}
	if more[0].Kind() != WidgetTrend || (Widget{ID: "x"}).Kind() != "" {
		t.Fatal("Kind does not name the one type a card sets")
	}
}
