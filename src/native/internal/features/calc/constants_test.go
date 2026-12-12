package calc

import "testing"

func TestConstantsByNameAndSymbol(t *testing.T) {
	checkRawCases(t, newTestCalculator(testNow), []rawCase{
		{"2 * c", "599584916"},
		{"c * 2", "599584916"},
		{"2 * speed of light", "599584916"},
		{"2 * Speed Of Light", "599584916"},
		{"10 * g", "98.0665"},
		{"10 * gravity", "98.0665"},
		{"G * 1e11", ""},
		{"G * 10000000000", "0.66743"},
		{"2 * pi", "6.28318530718"},
		{"tau / pi", "2"},
		{"τ / π", "2"},
		{"golden ratio * 2", "3.2360679775"},
		{"phi + 1", "2.61803398875"},
		{"avogadro * 2", "1.204428152e+24"},
		{"R * 2", "16.628925236"},
		{"2 * planck constant", "1.32521403e-33"},
		{"2 * boltzmann", "2.761298e-23"},
		{"elementary charge * 2", "3.204353268e-19"},
		{"electron charge * 1e19", ""},
		{"2 * hbar", "2.10914363529e-34"},
		{"C * 2", ""},
	})
}

func TestConstantSymbolsDoNotBreakUnits(t *testing.T) {
	checkRawCases(t, newTestCalculator(testNow), []rawCase{
		{"100 c to f", "212 °F"},
		{"10 g to kg", "0.01 kg"},
		{"5 kg to g", "5000 g"},
		{"1 h to min", "60 min"},
		{"5 g", ""},
		{"g", ""},
		{"c", ""},
		{"pi", ""},
		{"2e5", ""},
	})
}

func TestBareConstantNamesAnswerWithSymbolAndUnit(t *testing.T) {
	c := newTestCalculator(testNow)
	got, ok := c.Evaluate("speed of light")
	if !ok || got.Display != "299792458 m/s" || got.Raw != "299792458" {
		t.Fatalf("speed of light = %+v, %v", got, ok)
	}
	facts := map[string]string{}
	for _, line := range got.Detail {
		facts[line.Label] = line.Value
	}
	if facts["Symbol"] != "c" || facts["Constant"] != "Speed of light" || facts["Unit"] != "m/s" {
		t.Errorf("detail = %+v", got.Detail)
	}
	planck, ok := c.Evaluate("planck constant")
	if !ok || planck.Raw != "6.62607015e-34" {
		t.Errorf("planck constant = %+v, %v", planck, ok)
	}
	for _, name := range []string{"avogadro number", "boltzmann constant", "golden ratio", "electron charge", "gas constant"} {
		if _, ok := c.Evaluate(name); !ok {
			t.Errorf("%q has no answer", name)
		}
	}
	for _, name := range []string{"gravity", "tau", "pi", "e", "planck", "boltzmann", "avogadro", "lightspeed", "phi", "Planck"} {
		if _, ok := c.Evaluate(name); ok {
			t.Errorf("%q alone answers, which would shadow other results", name)
		}
	}
}

func TestSingleWordConstantsStillAnswerInArithmeticOrAfterEquals(t *testing.T) {
	checkRawCases(t, newTestCalculator(testNow), []rawCase{
		{"= planck", "6.62607015e-34"},
		{"avogadro * 1", "6.02214076e+23"},
	})
}
