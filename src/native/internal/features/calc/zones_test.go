package calc

import (
	"testing"
	"time"
)

func TestCityAndIANAZonesResolve(t *testing.T) {
	cases := map[string]string{
		"buenos aires":                   "America/Argentina/Buenos_Aires",
		"Buenos Aires":                   "America/Argentina/Buenos_Aires",
		"america/argentina/buenos_aires": "America/Argentina/Buenos_Aires",
		"europe/london":                  "Europe/London",
		"america/new york":               "America/New_York",
		"ASIA/TOKYO":                     "Asia/Tokyo",
		"ho chi minh":                    "Asia/Ho_Chi_Minh",
		"mumbai":                         "Asia/Kolkata",
		"sao paulo":                      "America/Sao_Paulo",
		"cape town":                      "Africa/Johannesburg",
		"auckland":                       "Pacific/Auckland",
		"sydney":                         "Australia/Sydney",
		"reykjavik":                      "Atlantic/Reykjavik",
		"Pacific/Honolulu":               "Pacific/Honolulu",
		"UTC":                            "UTC",
		"utc":                            "UTC",
	}
	var zones zoneCache
	for alias, want := range cases {
		got, loc, ok := zones.zoneForAlias(alias)
		if !ok || got != want || loc == nil {
			t.Errorf("zoneForAlias(%q) = %q, %v; want %q", alias, got, ok, want)
		}
	}
	for _, bad := range []string{"", "narnia", "../etc/passwd", "/etc/passwd", "europe/", "utc+15", "utc+5:99", "utc-13", "a/../b"} {
		if _, _, ok := zones.zoneForAlias(bad); ok {
			t.Errorf("zoneForAlias(%q) resolved", bad)
		}
	}
}

func TestEveryListedCityZoneLoads(t *testing.T) {
	var zones zoneCache
	for name, zone := range zoneAliases {
		if _, ok := zones.load(zone); !ok {
			t.Errorf("alias %q maps to %q, which does not load", name, zone)
		}
	}
	if len(zoneAliases) < 400 {
		t.Errorf("only %d zone names are known", len(zoneAliases))
	}
}

func TestFixedOffsetZones(t *testing.T) {
	c := newTestCalculator(testNow)
	checkRawCases(t, c, []rawCase{
		{"time in utc+2", "14:00"},
		{"time in UTC-5", "07:00"},
		{"time in gmt+5:30", "17:30"},
		{"time in utc+0530", "17:30"},
	})
}

func TestTimeInCitiesAndConversions(t *testing.T) {
	c := newTestCalculator(testNow)
	checkRawCases(t, c, []rawCase{
		{"time in buenos aires", "09:00"},
		{"time in Asia/Kolkata", "17:30"},
		{"time in mumbai", "17:30"},
		{"time in sydney", "22:00"},
		{"time in narnia", ""},
		{"3pm madrid in new york", "09:00"},
		{"3pm madrid in buenos aires", "10:00"},
		{"9am tokyo in utc", "00:00"},
		{"12:30 london in america/chicago", "06:30"},
		{"3pm madrid in narnia", ""},
	})
}

func TestNowAndUnixTime(t *testing.T) {
	c := newTestCalculator(testNow)
	checkRawCases(t, c, []rawCase{
		{"now in UTC", "2026-06-06 12:00"},
		{"now in tokyo", "2026-06-06 21:00"},
		{"now in los angeles", "2026-06-06 05:00"},
		{"now in narnia", ""},
		{"now in ab_", ""},
		{"now in foo__bar", ""},
		{"now in _", ""},
		{"now in a/_b", ""},
		{"now in New  York", "2026-06-06 08:00"},
		{"now in america/new__york", "2026-06-06 08:00"},
		{"now to unix", "1780747200"},
		{"unix now", "1780747200"},
		{"now in epoch", "1780747200"},
		{"unix 1700000000", "2023-11-14T22:13:20Z"},
		{"unix 1700000000000", "2023-11-14T22:13:20Z"},
		{"epoch 0", "1970-01-01T00:00:00Z"},
		{"unix -1", "1969-12-31T23:59:59Z"},
		{"2026-01-01 to unix", "1767225600"},
		{"2026-01-01 12:30:15 to unix", "1767270615"},
		{"2026-13-01 to unix", ""},
		{"2026-01-01 25:00 to unix", ""},
		{"unix", ""},
		{"unix abc", ""},
	})
	checkDisplayCases(t, c, []displayCase{
		{"now in tokyo", "Sat, Jun 6 21:00 JST"},
		{"unix 1700000000", "Tue, Nov 14 2023 22:13:20 UTC"},
	})
}

func TestIANACandidatesSkipEmptyWords(t *testing.T) {
	cases := map[string][]string{
		"ab_":              {"Ab", "ab_"},
		"foo__bar":         {"Foo_Bar", "foo__bar"},
		"america/new york": {"America/New_York", "america/new york"},
		"_":                nil,
	}
	for name, want := range cases {
		got := ianaCandidates(name)
		if len(got) != len(want) {
			t.Errorf("ianaCandidates(%q) = %q, want %q", name, got, want)
			continue
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("ianaCandidates(%q) = %q, want %q", name, got, want)
			}
		}
	}
}

func TestDateToUnixInSpringForwardGapIsShiftedWithANote(t *testing.T) {
	madrid, err := time.LoadLocation("Europe/Madrid")
	if err != nil {
		t.Fatal(err)
	}
	c := New(clockAt(testNow), madrid, nil)
	got, ok := c.Evaluate("2026-03-29 02:30 to unix")
	if !ok || got.Raw != "1774747800" {
		t.Fatalf("gap time = %+v, %v; want 03:30 CEST, 1774747800", got, ok)
	}
	note := ""
	for _, line := range got.Detail {
		if line.Label == "Note" {
			note = line.Value
		}
	}
	if note != "Clocks skip that time in Europe/Madrid; read as 03:30" {
		t.Errorf("note = %q in %+v", note, got.Detail)
	}
	plain, ok := c.Evaluate("2026-03-29 04:30 to unix")
	if !ok || plain.Raw != "1774751400" {
		t.Fatalf("after gap = %+v, %v", plain, ok)
	}
	for _, line := range plain.Detail {
		if line.Label == "Note" {
			t.Errorf("unshifted time has a note: %+v", plain.Detail)
		}
	}
}
