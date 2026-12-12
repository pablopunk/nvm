package calc

import "testing"

func TestExtendedUnitConversions(t *testing.T) {
	checkRawCases(t, newTestCalculator(testNow), []rawCase{
		{"10 m2 in ft2", "107.6391 ft²"},
		{"10 m² to sqft", "107.6391 ft²"},
		{"10 square meters to sq ft", "107.6391 ft²"},
		{"1 acre in m2", "4046.8564 m²"},
		{"1 hectare in acre", "2.4711 acre"},
		{"1 km2 to ha", "100 ha"},
		{"100 km/h in mph", "62.1371 mph"},
		{"60 mph in km/h", "96.5606 km/h"},
		{"10 knots in km/h", "18.52 km/h"},
		{"10 m/s to kph", "36 km/h"},
		{"1 mach to m/s", "340.29 m/s"},
		{"30 mpg in l/100km", "7.8405 L/100km"},
		{"8 l/100km in mpg", "29.4018 mpg"},
		{"10 km/l to l/100km", "10 L/100km"},
		{"0 mpg to l/100km", ""},
		{"1 atm in psi", "14.6959 psi"},
		{"1 bar in kpa", "100 kPa"},
		{"760 mmhg to atm", "1 atm"},
		{"1 kwh to kj", "3600 kJ"},
		{"1 kcal in cal", "1000 cal"},
		{"1 hp in kw", "0.7457 kW"},
		{"2 kw to w", "2000 W"},
		{"180 deg to rad", "3.1416 rad"},
		{"180° in rad", "3.1416 rad"},
		{"1 turn in degrees", "360 °"},
		{"10 kilos to lbs", "22.0462 lb"},
		{"1 tonne in kg", "1000 kg"},
		{"14 stone to kg", "88.9041 kg"},
		{"500 nm in um", "0.5 µm"},
		{"1 year to days", "365.25 day"},
		{"3 months in weeks", "13.0446 week"},
		{"5 ha to usd", ""},
		{"10 m2 to kg", ""},
		{"10 km/h to m", ""},
	})
}

func TestCompoundQuantities(t *testing.T) {
	checkRawCases(t, newTestCalculator(testNow), []rawCase{
		{"5 ft 3 in in cm", "160.02 cm"},
		{"5ft 3in to m", "1.6002 m"},
		{"1h 30m in minutes", "90 min"},
		{"1h 30m to timespan", "1h 30m"},
		{"1m 30s in seconds", "90 s"},
		{"1 m 20 cm in cm", "120 cm"},
		{"2 h 15 min 30 s in seconds", "8130 s"},
		{"1 week 2 days in hours", "216 h"},
		{"1 lb 8 oz in g", "680.3886 g"},
		{"5 ft 3 kg in cm", ""},
		{"5 ft 3 in in kg", ""},
		{"1 c 2 f in k", ""},
		{"1 mpg 2 mpg in kpl", ""},
	})
}

func TestUnitAliasNormalizationFoldsSuperscriptsAndSquare(t *testing.T) {
	for alias, want := range map[string]string{"M²": "m2", "Sq. Ft": "sq ft", "square  feet": "sq feet", "µm": "um", "ft³": "ft3"} {
		if got := normalizeUnitAlias(alias); got != want {
			t.Errorf("normalizeUnitAlias(%q) = %q, want %q", alias, got, want)
		}
	}
}
