package calc

import "testing"

func TestBillQuestionsAnswerTipTaxDiscountAndSplit(t *testing.T) {
	checkDisplayCases(t, newTestCalculator(testNow), []displayCase{
		{"20% tip on 84", "16.80"},
		{"15% tip on $84", "$12.60"},
		{"84 + 21% tax", "101.64"},
		{"84 plus 21% vat", "101.64"},
		{"84 with 10% tip", "92.40"},
		{"€1,200 + 21% tax", "€1,452.00"},
		{"30% off 120", "84.00"},
		{"30% off $120", "$84.00"},
		{"30% discount on 120", "84.00"},
		{"120 - 30% off", "84.00"},
		{"120 minus 25% discount", "90.00"},
		{"84 split 3", "28.00"},
		{"84 split between 4", "21.00"},
		{"84 split 3 ways", "28.00"},
		{"split 84 3 ways", "28.00"},
		{"split 84 between 3", "28.00"},
		{"84 / 3 people", "28.00"},
		{"$100 / 3 people", "$33.33"},
		{"20% tip on 84 split 3", "33.60"},
		{"84 + 20% tip split 2", "50.40"},
	})
}

func TestBillQuestionsKeepExistingMathAndRejectNonsense(t *testing.T) {
	checkRawCases(t, newTestCalculator(testNow), []rawCase{
		{"84 + 21%", "101.64"},
		{"20% of 84", "16.8"},
		{"84 / 3", "28"},
		{"84 split 0", ""},
		{"84 split 100000", ""},
		{"split", ""},
		{"20% tip on", ""},
		{"20% tip on abc", ""},
		{"abc split 3", ""},
		{"84 + 21% banana", ""},
	})
}

func TestBillResultsExplainTheirFigures(t *testing.T) {
	c := newTestCalculator(testNow)
	got, ok := c.Evaluate("20% tip on 84 split 3")
	if !ok || got.Kind != KindPercent {
		t.Fatalf("result = %+v, %v", got, ok)
	}
	want := map[string]string{"Amount": "84.00", "Tip (20%)": "16.80", "Total": "100.80", "People": "3", "Per person": "33.60"}
	for _, line := range got.Detail {
		if expected, has := want[line.Label]; has {
			if line.Value != expected {
				t.Errorf("%s = %q, want %q", line.Label, line.Value, expected)
			}
			delete(want, line.Label)
		}
	}
	if len(want) != 0 {
		t.Errorf("detail %+v lacks %v", got.Detail, want)
	}
	plain, _ := c.Evaluate("84 split 3")
	if plain.Kind != KindMath || plain.Value != 28 || plain.Raw != "28" {
		t.Errorf("84 split 3 = %+v", plain)
	}
}
