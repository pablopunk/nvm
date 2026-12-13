package api

import (
	"errors"
	"fmt"
	"time"
)

// TriggerType names a host event that can run a command or refresh a menu bar item. The host
// owns scheduling, enablement, no-overlap, backoff and diagnostics; the extension only declares.
type TriggerType string

const (
	TriggerStartup            TriggerType = "startup"
	TriggerInterval           TriggerType = "interval"
	TriggerFilesChanged       TriggerType = "files.changed"
	TriggerClipboardChanged   TriggerType = "clipboard.changed"
	TriggerAppFrontmostChange TriggerType = "app.frontmost.changed"
	// TriggerAppLaunched and TriggerAppTerminated run when apps start or quit; see AppEvent. DebounceMs only.
	TriggerAppLaunched   TriggerType = "app.launched"
	TriggerAppTerminated TriggerType = "app.terminated"
	TriggerWake          TriggerType = "wake"
	TriggerLogin         TriggerType = "login"
	// TriggerSchedule runs at a time of day on the wall clock, on the Days given or every day; see Trigger.At. A run
	// that fell due while the app was closed or the machine slept runs once when it is back. The launch reason is
	// "schedule", or "schedule" again for that catch-up run.
	TriggerSchedule TriggerType = "schedule"
)

// Weekday names a day of the week in a schedule trigger.
type Weekday string

// The days a schedule trigger may name.
const (
	Sunday    Weekday = "sun"
	Monday    Weekday = "mon"
	Tuesday   Weekday = "tue"
	Wednesday Weekday = "wed"
	Thursday  Weekday = "thu"
	Friday    Weekday = "fri"
	Saturday  Weekday = "sat"
)

// Weekdays are Monday to Friday, for Trigger.Days.
func Weekdays() []Weekday {
	return []Weekday{Monday, Tuesday, Wednesday, Thursday, Friday}
}

// ParseClockTime reads a time of day written as "HH:MM", 24 hours, such as "08:30". It returns the minutes since
// midnight.
func ParseClockTime(at string) (minutes int, err error) {
	parsed, err := time.Parse("15:04", at)
	if err != nil || len(at) != 5 {
		return 0, fmt.Errorf("schedule time %q is not HH:MM, such as \"08:30\"", at)
	}
	return parsed.Hour()*60 + parsed.Minute(), nil
}

// WeekdayOf is the time package's day for a Weekday name, and false for a name that is not a day.
func WeekdayOf(day Weekday) (time.Weekday, bool) {
	for index, name := range []Weekday{Sunday, Monday, Tuesday, Wednesday, Thursday, Friday, Saturday} {
		if name == day {
			return time.Weekday(index), true
		}
	}
	return 0, false
}

// WeekdayName is the Weekday name of a time package day.
func WeekdayName(day time.Weekday) Weekday {
	return []Weekday{Sunday, Monday, Tuesday, Wednesday, Thursday, Friday, Saturday}[day%7]
}

// FileKindFilter narrows files.changed events.
type FileKindFilter string

const (
	FileKindFile  FileKindFilter = "file"
	FileKindImage FileKindFilter = "image"
	FileKindVideo FileKindFilter = "video"
	FileKindMedia FileKindFilter = "media"
)

// minimumInterval floors interval triggers so that a typo cannot schedule a busy loop.
const minimumInterval = time.Second

// Trigger is one declarative trigger intent. Fields are read according to Type; unused fields
// must stay zero so that Validate can reject mistakes such as a debounce on a startup trigger.
type Trigger struct {
	Type    TriggerType `json:"type"`
	DelayMs int64       `json:"delayMs,omitempty"`
	// Every is a Go duration string such as "30s" or "5m". Interval only; at least one second.
	Every string `json:"every,omitempty"`
	// Roots, DebounceMs, IncludeHidden, Extensions, FileKind and Ignore configure files.changed.
	// The host expands "~" in roots and watches with a bounded launch context.
	Roots         []string       `json:"roots,omitempty"`
	DebounceMs    int64          `json:"debounceMs,omitempty"`
	IncludeHidden bool           `json:"includeHidden,omitempty"`
	Extensions    []string       `json:"extensions,omitempty"`
	FileKind      FileKindFilter `json:"fileKind,omitempty"`
	Ignore        []string       `json:"ignore,omitempty"`
	// At is the time of day of a schedule trigger, "HH:MM" on a 24-hour wall clock in the user's time zone. Days are
	// the days of the week it runs on; empty means every day. The time stays the same wall-clock time across a change
	// of daylight saving time. Schedule only.
	At   string    `json:"at,omitempty"`
	Days []Weekday `json:"days,omitempty"`
}

// Validate checks the trigger type and the fields that type requires.
func (t Trigger) Validate() error {
	switch t.Type {
	case TriggerStartup, TriggerWake, TriggerLogin:
		return nil
	case TriggerInterval:
		return validateInterval(t.Every)
	case TriggerFilesChanged:
		return validateFilesChanged(t)
	case TriggerSchedule:
		return validateSchedule(t)
	case TriggerClipboardChanged, TriggerAppFrontmostChange, TriggerAppLaunched, TriggerAppTerminated:
		return nil
	}
	return fmt.Errorf("unknown trigger type %q", t.Type)
}

func validateSchedule(t Trigger) error {
	if _, err := ParseClockTime(t.At); err != nil {
		return err
	}
	for _, day := range t.Days {
		if _, ok := WeekdayOf(day); !ok {
			return fmt.Errorf("unknown weekday %q, use sun, mon, tue, wed, thu, fri or sat", day)
		}
	}
	return nil
}

func validateInterval(every string) error {
	if every == "" {
		return errors.New("interval trigger needs every, e.g. \"5m\"")
	}
	duration, err := time.ParseDuration(every)
	if err != nil {
		return fmt.Errorf("interval %q is not a duration: %v", every, err)
	}
	if duration < minimumInterval {
		return fmt.Errorf("interval %q is below the one second minimum", every)
	}
	return nil
}

func validateFilesChanged(t Trigger) error {
	if len(t.Roots) == 0 {
		return errors.New("files.changed needs at least one root")
	}
	if t.FileKind != "" && !oneOf(t.FileKind, FileKindFile, FileKindImage, FileKindVideo, FileKindMedia) {
		return fmt.Errorf("unknown file kind %q", t.FileKind)
	}
	return nil
}
