package api

import (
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
		"many rows":   {[]Widget{{ID: "a", Rows: []WidgetRow{{Title: "1"}, {Title: "2"}, {Title: "3"}, {Title: "4"}}}}, "at most 3 rows"},
		"bad percent": {[]Widget{{ID: "a", Title: "x", Progress: new(float64(2))}}, "between 0 and 1"},
	}
	for name, tc := range cases {
		err := ValidateWidgets(tc.widgets)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error %v, want %q", name, err, tc.want)
		}
	}
	open := OpenURL("Open", "https://example.com")
	ok := []Widget{{ID: "a", Title: "15°", Progress: Fraction(1.4), Action: &open}, {ID: "b", Header: "Today", Rows: []WidgetRow{{Title: "Busy"}}}}
	if err := ValidateWidgets(ok); err != nil {
		t.Fatalf("valid cards refused: %v", err)
	}
	if *ok[0].Progress != 1 {
		t.Fatalf("Fraction did not clamp: %v", *ok[0].Progress)
	}
}
