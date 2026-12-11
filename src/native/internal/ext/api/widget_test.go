package api

import (
	"math"
	"strings"
	"testing"
)

func TestValidateWidgetsRefusesCardsTheStripCannotDraw(t *testing.T) {
	cases := map[string]struct {
		widgets []Widget
		want    string
	}{
		"no id":       {[]Widget{{Title: "15°"}}, "needs an id"},
		"nothing":     {[]Widget{{ID: "a"}}, "needs a title"},
		"twice":       {[]Widget{{ID: "a", Title: "x"}, {ID: "a", Title: "y"}}, "used twice"},
		"too many":    {[]Widget{{ID: "a", Title: "x"}, {ID: "b", Title: "x"}, {ID: "c", Title: "x"}, {ID: "d", Title: "x"}}, "at most 3 widgets"},
		"row title":   {[]Widget{{ID: "a", Rows: []WidgetRow{{Accessory: "16:30"}}}}, "row without a title"},
		"many rows":   {[]Widget{{ID: "a", Rows: make13Rows()}}, "at most 12 rows"},
		"row action":  {[]Widget{{ID: "a", Rows: []WidgetRow{{Title: "1", Action: &Action{Kind: ActionRun}}}}}, "ref"},
		"two shapes":  {[]Widget{{ID: "a", Rows: []WidgetRow{{Title: "1"}}, Chart: []float64{1, 2}}}, "one of rows"},
		"many rings":  {[]Widget{{ID: "a", Rings: []WidgetRing{{Value: "1"}, {Value: "2"}, {Value: "3"}}}}, "at most 2 rings"},
		"ring value":  {[]Widget{{ID: "a", Rings: []WidgetRing{{Label: "Credits", Fraction: 0.5}}}}, "ring without a value"},
		"ring range":  {[]Widget{{ID: "a", Rings: []WidgetRing{{Value: "9%", Fraction: 1.5}}}}, "ring fraction"},
		"short chart": {[]Widget{{ID: "a", Title: "7,046.57", Chart: []float64{1}}}, "from 2 to"},
		"nan chart":   {[]Widget{{ID: "a", Title: "7,046.57", Chart: []float64{1, math.NaN()}}}, "not finite"},
		"bad action":  {[]Widget{{ID: "a", Title: "x", Actions: []Action{{Kind: ActionRun}}}}, "ref"},
		"bad percent": {[]Widget{{ID: "a", Title: "x", Progress: new(float64(2))}}, "between 0 and 1"},
	}
	for name, tc := range cases {
		err := ValidateWidgets(tc.widgets)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error %v, want %q", name, err, tc.want)
		}
	}
	open := OpenURL("Open", "https://example.com")
	ok := []Widget{{ID: "a", Title: "15°", Progress: Fraction(1.4), Action: &open}, {ID: "b", Header: "Today", Rows: []WidgetRow{{Title: "Busy", Action: &open}}},
		{ID: "c", Rings: []WidgetRing{{Value: "9,982", Label: "Credits", Fraction: 0.62}, {Value: "9%", Label: "Weekly", Fraction: 0.09}}}}
	if err := ValidateWidgets(ok); err != nil {
		t.Fatalf("valid cards refused: %v", err)
	}
	if *ok[0].Progress != 1 {
		t.Fatalf("Fraction did not clamp: %v", *ok[0].Progress)
	}
}

func make13Rows() []WidgetRow {
	rows := make([]WidgetRow, 13)
	for i := range rows {
		rows[i].Title = "row"
	}
	return rows
}

func TestCardActionsPutTheSingleActionFirst(t *testing.T) {
	open, next := OpenURL("Open", "https://example.com"), Run("next", "Next", nil)
	w := Widget{ID: "a", Title: "x", Action: &open, Actions: []Action{next}}
	got := w.CardActions()
	if len(got) != 2 || got[0].Title != "Open" || got[1].Title != "Next" {
		t.Fatalf("CardActions = %+v", got)
	}
	if got := (Widget{Actions: []Action{next}}).CardActions(); len(got) != 1 || got[0].Title != "Next" {
		t.Fatalf("Actions alone = %+v", got)
	}
}

func TestChartCardIsAValidShape(t *testing.T) {
	w := Widget{ID: "spx", Header: "S&P 500", Title: "7,046.57", Detail: "−2.91%", Accent: ColorRed, Chart: []float64{7210, 7180, 7120, 7046.57}}
	if err := w.Validate(); err != nil {
		t.Fatalf("chart refused: %v", err)
	}
}
