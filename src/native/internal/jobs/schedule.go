package jobs

import (
	"fmt"
	"time"
)

// Weekdays is a set of days of the week. The zero set means every day.
type Weekdays uint8

// Weekday sets.
const (
	EveryDay Weekdays = 0
	// Workdays is Monday to Friday.
	Workdays = Weekdays(1<<time.Monday | 1<<time.Tuesday | 1<<time.Wednesday | 1<<time.Thursday | 1<<time.Friday)
)

// OnDays is the set that holds exactly days.
func OnDays(days ...time.Weekday) Weekdays {
	var set Weekdays
	for _, day := range days {
		set |= 1 << day
	}
	return set
}

// Includes reports whether day is in the set. The zero set includes every day.
func (w Weekdays) Includes(day time.Weekday) bool {
	return w == EveryDay || w&(1<<day) != 0
}

// validWeekdays is every bit a weekday may use.
const validWeekdays Weekdays = 1<<7 - 1

// nextAfter is the first time after the given instant that a schedule trigger is due: a day of its weekday set, at its
// time of day on that day's wall clock in the trigger's zone. Wall-clock arithmetic is what keeps "08:30" at 08:30
// across a change of daylight saving time: a time that does not exist that day (the clock skipped it) runs at the
// moment the clock reaches it, and a time that happens twice runs once, at its first occurrence. It returns the zero
// time when the weekday set has no day.
func (t Trigger) nextAfter(after time.Time) time.Time {
	loc := t.zone(after)
	year, month, day := after.In(loc).Date()
	for offset := 0; offset <= 7; offset++ {
		at := t.occurrenceOn(loc, year, month, day+offset)
		if !at.IsZero() && at.After(after) {
			return at
		}
	}
	return time.Time{}
}

// previousAtOrBefore is the last time at or before the given instant that a schedule trigger was due, or the zero
// time when the weekday set has no day.
func (t Trigger) previousAtOrBefore(before time.Time) time.Time {
	loc := t.zone(before)
	year, month, day := before.In(loc).Date()
	for offset := 0; offset <= 7; offset++ {
		at := t.occurrenceOn(loc, year, month, day-offset)
		if !at.IsZero() && !at.After(before) {
			return at
		}
	}
	return time.Time{}
}

// occurrenceOn is the trigger's time on one calendar day, or the zero time when its weekday set skips that day. The
// day may be out of range for its month: time.Date normalises it. A time the clock shows twice, when it falls back,
// is its first occurrence, so the run happens once and as early as the wall clock says.
func (t Trigger) occurrenceOn(loc *time.Location, year int, month time.Month, day int) time.Time {
	noon := time.Date(year, month, day, 12, 0, 0, 0, loc)
	if !t.Days.Includes(noon.Weekday()) {
		return time.Time{}
	}
	year, month, day = noon.Date()
	return firstOccurrence(time.Date(year, month, day, int(t.At/time.Hour), int(t.At%time.Hour/time.Minute), 0, 0, loc))
}

// firstOccurrence is the earlier instant that shows the same wall-clock time as at, when the clock fell back across it,
// and at otherwise. time.Date does not promise which of the two it returns for such a time.
func firstOccurrence(at time.Time) time.Time {
	_, offsetBefore := at.Add(-12 * time.Hour).Zone()
	_, offsetAfter := at.Add(12 * time.Hour).Zone()
	if offsetBefore <= offsetAfter {
		return at
	}
	earlier := at.Add(-time.Duration(offsetBefore-offsetAfter) * time.Second)
	if sameWallClock(earlier, at) {
		return earlier
	}
	return at
}

func sameWallClock(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd && a.Hour() == b.Hour() && a.Minute() == b.Minute()
}

// zone is the trigger's zone, or the zone of the clock reading when it names none.
func (t Trigger) zone(reading time.Time) *time.Location {
	if t.Zone != nil {
		return t.Zone
	}
	return reading.Location()
}

// missedSchedule reports whether a schedule trigger fell due after the last finished run and before now, which means
// the app was closed or asleep at the time. A job that never finished a run has nothing to catch up on.
func missedSchedule(t Trigger, lastFinished, now time.Time) bool {
	if t.Missed == MissedSkip || lastFinished.IsZero() {
		return false
	}
	due := t.previousAtOrBefore(now)
	return !due.IsZero() && due.After(lastFinished)
}

// validateSchedule checks a schedule trigger: a time of day on a whole minute and a set of days.
func (t Trigger) validateSchedule() error {
	if t.At < 0 || t.At >= 24*time.Hour || t.At%time.Minute != 0 {
		return fmt.Errorf("schedule time %s is not a minute of the day", t.At)
	}
	if t.Days&^validWeekdays != 0 {
		return fmt.Errorf("schedule days %b hold more than seven days", t.Days)
	}
	if t.Every != 0 || t.Event != "" || t.Debounce != 0 || t.MaxWait != 0 || t.Delay < 0 {
		return fmt.Errorf("schedule takes only at, days, zone, delay and missed")
	}
	if t.Missed != "" && t.Missed != MissedCatchUpOnce && t.Missed != MissedSkip {
		return fmt.Errorf("unknown missed policy %q", t.Missed)
	}
	return nil
}
