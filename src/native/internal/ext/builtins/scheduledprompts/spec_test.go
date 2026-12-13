package scheduledprompts

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func TestParseSpecReadsTimesDaysAndRepeats(t *testing.T) {
	cases := []struct {
		text string
		want api.Trigger
		says string
	}{
		{"daily 08:30", api.Trigger{Type: api.TriggerSchedule, At: "08:30"}, "Every day at 08:30"},
		{"8:30", api.Trigger{Type: api.TriggerSchedule, At: "08:30"}, "Every day at 08:30"},
		{"every day at 6pm", api.Trigger{Type: api.TriggerSchedule, At: "18:00"}, "Every day at 18:00"},
		{"weekdays 18:00", api.Trigger{Type: api.TriggerSchedule, At: "18:00", Days: api.Weekdays()}, "Weekdays at 18:00"},
		{"Mon, Wed 9am", api.Trigger{Type: api.TriggerSchedule, At: "09:00", Days: []api.Weekday{api.Monday, api.Wednesday}}, "Mon Wed at 09:00"},
		{"weekends 12am", api.Trigger{Type: api.TriggerSchedule, At: "00:00", Days: []api.Weekday{api.Saturday, api.Sunday}}, "Weekends at 00:00"},
		{"every 2h", api.Trigger{Type: api.TriggerInterval, Every: "2h0m0s"}, "Every 2 hours"},
		{"every 90 minutes", api.Trigger{Type: api.TriggerInterval, Every: "1h30m0s"}, "Every 90 minutes"},
		{"hourly", api.Trigger{Type: api.TriggerInterval, Every: "1h0m0s"}, "Every hour"},
	}
	for _, tt := range cases {
		got, ok := parseSpec(tt.text)
		if !ok || got.Type != tt.want.Type || got.At != tt.want.At || got.Every != tt.want.Every || len(got.Days) != len(tt.want.Days) {
			t.Errorf("parseSpec(%q) = %+v, %v; want %+v", tt.text, got, ok, tt.want)
			continue
		}
		if err := got.Validate(); err != nil {
			t.Errorf("parseSpec(%q) gave a trigger the API refuses: %v", tt.text, err)
		}
		if said := describe([]api.Trigger{got}); said != tt.says {
			t.Errorf("describe(%q) = %q, want %q", tt.text, said, tt.says)
		}
	}
}

func TestParseSpecRefusesWhatIsNotASchedule(t *testing.T) {
	for _, text := range []string{"", "soon", "25:00", "8:75", "13pm", "every 1m", "every 4 weeks", "weekdays", "mon"} {
		if trigger, ok := parseSpec(text); ok {
			t.Errorf("parseSpec(%q) = %+v, want it refused", text, trigger)
		}
	}
}
