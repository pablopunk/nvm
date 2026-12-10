package agenda

import (
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func TestRowsListTheNextTimedEventsThenAllDayOnes(t *testing.T) {
	now := time.Date(2026, 12, 10, 16, 0, 0, 0, time.UTC)
	at := func(h, m int) int64 { return time.Date(2026, 12, 10, h, m, 0, 0, time.UTC).UnixMilli() }
	events := []api.CalendarEvent{
		{Title: "Standup", StartMs: at(9, 0), EndMs: at(9, 15)},
		{Title: "Busy", StartMs: at(0, 0), EndMs: at(23, 59), AllDay: true, Color: "#e03131"},
		{Title: "Review", StartMs: at(15, 30), EndMs: at(16, 30), Color: "#1c7ed6"},
		{Title: "Nina", StartMs: at(16, 30), EndMs: at(17, 0)},
	}
	rows := rowsOf(events, now)
	want := []api.WidgetRow{{Title: "Review", Accessory: "Now", Color: api.ColorBlue}, {Title: "Nina", Accessory: "16:30", Color: api.ColorNone}}
	if len(rows) != len(want) {
		t.Fatalf("rows = %+v", rows)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, rows[i], want[i])
		}
	}
	if rows := rowsOf(nil, now); len(rows) != 1 || rows[0].Title != "No more events today" {
		t.Fatalf("empty day = %+v", rows)
	}
}

func TestToneIsTheNearestPaletteColorByHue(t *testing.T) {
	cases := map[string]api.Color{
		"#e03131": api.ColorRed, "#f08c00": api.ColorOrange, "#fab005": api.ColorYellow, "#2f9e44": api.ColorGreen,
		"#1098ad": api.ColorTeal, "#1c7ed6": api.ColorBlue, "#7048e8": api.ColorPurple, "#d6336c": api.ColorPink,
		"#868e96": api.ColorNone, "nonsense": api.ColorNone,
	}
	for hex, want := range cases {
		if got := toneOf(hex); got != want {
			t.Errorf("toneOf(%s) = %s, want %s", hex, got, want)
		}
	}
}
