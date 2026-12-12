package scheduledprompts

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// minInterval is the shortest repeat a prompt may have: a model call every minute would spend the user's quota while
// they are away.
const minInterval = 5 * time.Minute

var (
	intervalWords = regexp.MustCompile(`^(?:every|each)\s+(\d+)\s*(m|min|mins|minutes?|h|hr|hrs|hours?)$`)
	oneHourWords  = regexp.MustCompile(`^(?:every|each|hourly)(?:\s+hour)?$`)
	clockWords    = regexp.MustCompile(`^(\d{1,2})(?::(\d{2}))?\s*(am|pm)?$`)
)

// dayNames maps the words people type to the days they mean.
var dayNames = map[string][]api.Weekday{
	"sun": {api.Sunday}, "sunday": {api.Sunday}, "mon": {api.Monday}, "monday": {api.Monday},
	"tue": {api.Tuesday}, "tues": {api.Tuesday}, "tuesday": {api.Tuesday}, "wed": {api.Wednesday}, "wednesday": {api.Wednesday},
	"thu": {api.Thursday}, "thur": {api.Thursday}, "thurs": {api.Thursday}, "thursday": {api.Thursday},
	"fri": {api.Friday}, "friday": {api.Friday}, "sat": {api.Saturday}, "saturday": {api.Saturday},
	"weekdays": api.Weekdays(), "weekday": api.Weekdays(), "weekends": {api.Saturday, api.Sunday}, "weekend": {api.Saturday, api.Sunday},
	"daily": nil, "everyday": nil,
}

// parseSpec reads what the user typed as a schedule: a time of day with optional days ("weekdays 18:00", "mon wed 9am",
// "daily 07:30"), or a repeat ("every 2h"). It reports false for anything else.
func parseSpec(text string) (api.Trigger, bool) {
	text = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(text, ",", " ")))
	text = strings.ReplaceAll(text, "every day", "daily")
	if trigger, ok := parseInterval(text); ok {
		return trigger, true
	}
	var days []api.Weekday
	var clock string
	for _, word := range strings.Fields(strings.NewReplacer(" at ", " ", " on ", " ").Replace(" " + text + " ")) {
		if named, ok := dayNames[word]; ok {
			days = append(days, named...)
			continue
		}
		if clock != "" {
			clock += " "
		}
		clock += word
	}
	at, ok := parseClock(clock)
	if !ok {
		return api.Trigger{}, false
	}
	return api.Trigger{Type: api.TriggerSchedule, At: at, Days: uniqueDays(days)}, true
}

// parseInterval reads "every 2h" and "every 30 minutes".
func parseInterval(text string) (api.Trigger, bool) {
	if oneHourWords.MatchString(text) {
		return api.Trigger{Type: api.TriggerInterval, Every: time.Hour.String()}, true
	}
	match := intervalWords.FindStringSubmatch(text)
	if match == nil {
		return api.Trigger{}, false
	}
	count, _ := strconv.Atoi(match[1])
	unit := time.Minute
	if strings.HasPrefix(match[2], "h") {
		unit = time.Hour
	}
	every := time.Duration(count) * unit
	if every < minInterval || every > 7*24*time.Hour {
		return api.Trigger{}, false
	}
	return api.Trigger{Type: api.TriggerInterval, Every: every.String()}, true
}

// parseClock reads "8:30", "08:30", "6pm" and "6:15 pm" as "HH:MM".
func parseClock(text string) (string, bool) {
	match := clockWords.FindStringSubmatch(strings.TrimSpace(text))
	if match == nil {
		return "", false
	}
	hour, _ := strconv.Atoi(match[1])
	minute, _ := strconv.Atoi(match[2])
	switch match[3] {
	case "am":
		if hour < 1 || hour > 12 {
			return "", false
		}
		hour %= 12
	case "pm":
		if hour < 1 || hour > 12 {
			return "", false
		}
		hour = hour%12 + 12
	}
	if hour > 23 || minute > 59 {
		return "", false
	}
	return fmt.Sprintf("%02d:%02d", hour, minute), true
}

// uniqueDays keeps each day once, in week order starting on Monday.
func uniqueDays(days []api.Weekday) []api.Weekday {
	var out []api.Weekday
	for _, day := range append(api.Weekdays(), api.Saturday, api.Sunday) {
		for _, wanted := range days {
			if wanted == day {
				out = append(out, day)
				break
			}
		}
	}
	return out
}

// describe says a prompt's triggers in words: "Every day at 08:30", "Weekdays at 18:00", "Every 2 hours".
func describe(triggers []api.Trigger) string {
	parts := make([]string, 0, len(triggers))
	for _, trigger := range triggers {
		parts = append(parts, describeOne(trigger))
	}
	return strings.Join(parts, ", ")
}

func describeOne(trigger api.Trigger) string {
	if trigger.Type == api.TriggerInterval {
		every, _ := time.ParseDuration(trigger.Every)
		if every%time.Hour == 0 {
			return everyN(int(every/time.Hour), "hour")
		}
		return everyN(int(every/time.Minute), "minute")
	}
	return describeDays(trigger.Days) + " at " + trigger.At
}

func everyN(count int, unit string) string {
	if count == 1 {
		return "Every " + unit
	}
	return fmt.Sprintf("Every %d %ss", count, unit)
}

func describeDays(days []api.Weekday) string {
	switch {
	case len(days) == 0 || len(days) == 7:
		return "Every day"
	case sameDays(days, api.Weekdays()):
		return "Weekdays"
	case sameDays(days, []api.Weekday{api.Saturday, api.Sunday}):
		return "Weekends"
	}
	names := make([]string, 0, len(days))
	for _, day := range days {
		names = append(names, strings.ToUpper(string(day[:1]))+string(day[1:]))
	}
	return strings.Join(names, " ")
}

func sameDays(a, b []api.Weekday) bool {
	return len(a) == len(b) && len(uniqueDays(append(append([]api.Weekday{}, a...), b...))) == len(a)
}
