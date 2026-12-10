package weather

import "testing"

func TestSkyReadsWeatherCodesAndShowsTheMoonAtNight(t *testing.T) {
	cases := []struct {
		code  int
		day   bool
		title string
		icon  string
	}{
		{0, true, "Sunny", "sun"},
		{0, false, "Clear", "moon"},
		{1, true, "Mostly Clear", "cloud-sun"},
		{2, false, "Partly Cloudy", "cloud-moon"},
		{3, true, "Cloudy", "cloud"},
		{45, true, "Fog", "cloud-fog"},
		{53, true, "Drizzle", "cloud-drizzle"},
		{63, true, "Rain", "cloud-rain"},
		{81, true, "Rain", "cloud-rain"},
		{73, true, "Snow", "cloud-snow"},
		{95, true, "Thunderstorm", "cloud-lightning"},
		{42, true, "Cloudy", "cloud"},
	}
	for _, tc := range cases {
		if got := skyOf(tc.code, tc.day); got.title != tc.title || got.icon != tc.icon {
			t.Errorf("skyOf(%d, %v) = %+v, want %s %s", tc.code, tc.day, got, tc.title, tc.icon)
		}
	}
}

func TestForecastCardShowsTemperaturePlaceSkyAndRange(t *testing.T) {
	card := (&forecast{place: "Barcelona", temperature: 15.3, high: 15.4, low: 6.6, code: 1, day: true}).widget()
	if card.Title != "15°" || card.Subtitle != "Barcelona" || card.Detail != "Mostly Clear" || card.DetailSubtitle != "H:15° L:7°" {
		t.Fatalf("card = %+v", card)
	}
	if card.Action == nil || card.Validate() != nil {
		t.Fatalf("card action %+v, validate %v", card.Action, card.Validate())
	}
}
