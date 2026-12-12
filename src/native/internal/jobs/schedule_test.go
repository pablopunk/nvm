package jobs

import (
	"testing"
	"time"
	_ "time/tzdata"
)

func zoneNamed(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func dailyAt(hour, minute int, days Weekdays) Trigger {
	return Trigger{Kind: TriggerSchedule, At: time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute, Days: days}
}

func TestNextAfterSkipsDaysOutsideTheWeekdaySet(t *testing.T) {
	weekdays := dailyAt(18, 0, Workdays)
	friday := time.Date(2026, time.January, 2, 18, 0, 0, 0, time.UTC)
	got := weekdays.nextAfter(friday)
	want := time.Date(2026, time.January, 5, 18, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("after Friday 18:00 next = %s, want Monday %s", got, want)
	}
	if got := weekdays.nextAfter(friday.Add(-time.Second)); !got.Equal(friday) {
		t.Fatalf("just before Friday 18:00 next = %s, want %s", got, friday)
	}
}

func TestNextAfterKeepsTheWallClockTimeAcrossDaylightSavingChanges(t *testing.T) {
	newYork := zoneNamed(t, "America/New_York")
	trigger := dailyAt(8, 30, EveryDay)
	trigger.Zone = newYork
	// 2026-03-08 is the spring-forward day: 08:30 that day is UTC-4, the day before it was UTC-5.
	before := time.Date(2026, time.March, 7, 8, 30, 0, 0, newYork)
	next := trigger.nextAfter(before)
	if want := time.Date(2026, time.March, 8, 8, 30, 0, 0, newYork); !next.Equal(want) {
		t.Fatalf("next = %s, want %s", next, want)
	}
	if gap := next.Sub(before); gap != 23*time.Hour {
		t.Fatalf("the spring-forward day is %s long, want 23h", gap)
	}
	fall := time.Date(2026, time.October, 31, 8, 30, 0, 0, newYork)
	if gap := trigger.nextAfter(fall).Sub(fall); gap != 25*time.Hour {
		t.Fatalf("the fall-back day is %s long, want 25h", gap)
	}
}

func TestNextAfterRunsATimeTheClockSkippedOnceAndATimeItRepeatedOnce(t *testing.T) {
	newYork := zoneNamed(t, "America/New_York")
	trigger := dailyAt(2, 30, EveryDay)
	trigger.Zone = newYork
	skipped := trigger.nextAfter(time.Date(2026, time.March, 8, 0, 0, 0, 0, newYork))
	if skipped.Day() != 8 || !skipped.After(time.Date(2026, time.March, 8, 0, 0, 0, 0, newYork)) {
		t.Fatalf("a skipped 02:30 runs on the same day, got %s", skipped)
	}
	if again := trigger.nextAfter(skipped); again.Day() != 9 {
		t.Fatalf("after the skipped time ran, next is the next day, got %s", again)
	}

	repeated := dailyAt(1, 30, EveryDay)
	repeated.Zone = newYork
	first := repeated.nextAfter(time.Date(2026, time.November, 1, 0, 0, 0, 0, newYork))
	if again := repeated.nextAfter(first); again.Day() != 2 {
		t.Fatalf("01:30 happens twice on 2026-11-01 but runs once, next after %s is %s", first, again)
	}
}

func TestScheduleRunsAtTheTimeOfDayAndEachDayAfter(t *testing.T) {
	h := newHarness(t)
	st := newStepper()
	mustRegister(t, h, Definition{ID: "daily", Title: "Daily", Triggers: []Trigger{dailyAt(9, 30, EveryDay)}, Run: st.fn})
	noRunStarted(t, st)
	if next := h.jobNamed("daily").NextRunAt; !next.Equal(time.Date(2026, time.January, 1, 9, 30, 0, 0, time.UTC)) {
		t.Fatalf("next run = %s", next)
	}

	h.advanceWhenDue(30 * time.Minute)
	if run := h.nextRun(st); run.Reason != ReasonSchedule {
		t.Fatalf("reason = %q", run.Reason)
	}
	h.awaitJob("daily", succeeded)

	h.advanceWhenDue(24 * time.Hour)
	h.nextRun(st)
	if next := h.awaitJob("daily", func(s Snapshot) bool { return s.Runs == 2 }).NextRunAt; !next.Equal(time.Date(2026, time.January, 3, 9, 30, 0, 0, time.UTC)) {
		t.Fatalf("next run after the second = %s", next)
	}
}

func TestScheduleRunsOnceAfterASleepThatSpannedSeveralDueTimes(t *testing.T) {
	h := newHarness(t)
	st := newStepper()
	mustRegister(t, h, Definition{ID: "daily", Title: "Daily", Triggers: []Trigger{dailyAt(9, 30, EveryDay)}, Run: st.fn})
	h.clock.AwaitTimerDueIn(30 * time.Minute)

	h.clock.Jump(50 * time.Hour)
	if run := h.nextRun(st); run.Reason != ReasonSchedule {
		t.Fatalf("reason = %q", run.Reason)
	}
	h.awaitJob("daily", func(s Snapshot) bool { return s.Runs == 1 && !s.Running })
	noRunStarted(t, st)
	if next := h.jobNamed("daily").NextRunAt; !next.Equal(time.Date(2026, time.January, 4, 9, 30, 0, 0, time.UTC)) {
		t.Fatalf("next run = %s, want the first due time after the wake", next)
	}
}

func TestScheduleDoesNotRunWhenTheWakeFindsNothingDue(t *testing.T) {
	h := newHarness(t)
	st := newStepper()
	mustRegister(t, h, Definition{ID: "daily", Title: "Daily", Triggers: []Trigger{dailyAt(18, 0, EveryDay)}, Run: st.fn})
	h.clock.AwaitTimerDueIn(9 * time.Hour)
	h.sched.broadcastWake()
	h.clock.Advance(time.Hour)
	h.awaitJob("daily", func(s Snapshot) bool { return !s.NextRunAt.IsZero() })
	noRunStarted(t, st)
	h.advanceWhenDue(8 * time.Hour)
	h.nextRun(st)
}

func TestScheduleCatchesUpOnceAfterTheAppWasClosedAcrossADueTime(t *testing.T) {
	h := newHarness(t)
	st := newStepper()
	def := Definition{ID: "daily", Title: "Daily", Triggers: []Trigger{dailyAt(9, 30, EveryDay)}, Run: st.fn}
	mustRegister(t, h, def)
	h.advanceWhenDue(30 * time.Minute)
	h.nextRun(st)
	h.awaitJob("daily", succeeded)

	h.restart()
	h.clock.Advance(3 * 24 * time.Hour)
	mustRegister(t, h, def)
	if run := h.nextRun(st); run.Reason != ReasonMissed || run.Payload[MissedTrigger] != TriggerSchedule {
		t.Fatalf("reason = %q, payload %v; want a catch-up of the schedule", run.Reason, run.Payload)
	}
	h.awaitJob("daily", func(s Snapshot) bool { return s.Runs == 2 && !s.Running })
	noRunStarted(t, st)
}

func TestScheduleSkipsAMissedRunWhenAsked(t *testing.T) {
	h := newHarness(t)
	st := newStepper()
	trigger := dailyAt(9, 30, EveryDay)
	trigger.Missed = MissedSkip
	def := Definition{ID: "daily", Title: "Daily", Triggers: []Trigger{trigger}, Run: st.fn}
	mustRegister(t, h, def)
	h.advanceWhenDue(30 * time.Minute)
	h.nextRun(st)
	h.awaitJob("daily", succeeded)

	h.restart()
	h.clock.Advance(3 * 24 * time.Hour)
	mustRegister(t, h, def)
	noRunStarted(t, st)
}

func TestScheduleTriggerValidation(t *testing.T) {
	bad := []Trigger{
		{Kind: TriggerSchedule, At: 24 * time.Hour},
		{Kind: TriggerSchedule, At: -time.Minute},
		{Kind: TriggerSchedule, At: 8*time.Hour + time.Second},
		{Kind: TriggerSchedule, At: time.Hour, Days: 1 << 7},
		{Kind: TriggerSchedule, At: time.Hour, Every: time.Hour},
		{Kind: TriggerInterval, Every: time.Hour, At: time.Hour},
		{Kind: TriggerStartup, Days: Workdays},
	}
	for _, trigger := range bad {
		if err := trigger.validate(); err == nil {
			t.Errorf("%+v should be refused", trigger)
		}
	}
	if err := dailyAt(8, 30, Workdays).validate(); err != nil {
		t.Fatal(err)
	}
}

func TestAWallClockTimeShownTwiceWhenTheClockFallsBackRunsAtItsFirstOccurrence(t *testing.T) {
	madrid := zoneNamed(t, "Europe/Madrid")
	trigger := dailyAt(2, 30, EveryDay)
	trigger.Zone = madrid
	// On 25 October 2026 Madrid falls back from 03:00 CEST to 02:00 CET, so 02:30 shows twice.
	midnight := time.Date(2026, time.October, 25, 0, 0, 0, 0, madrid)
	next := trigger.nextAfter(midnight)
	if want := time.Date(2026, time.October, 25, 0, 30, 0, 0, time.UTC); !next.Equal(want) {
		t.Fatalf("next = %v, want the first 02:30 (%v)", next.UTC(), want)
	}
	if again := trigger.nextAfter(next); !again.Equal(time.Date(2026, time.October, 26, 1, 30, 0, 0, time.UTC)) {
		t.Fatalf("after the first 02:30 the next run is %v, want the next day, not the second 02:30", again.UTC())
	}
	if previous := trigger.previousAtOrBefore(next.Add(90 * time.Minute)); !previous.Equal(next) {
		t.Fatalf("previous = %v, want the first 02:30", previous.UTC())
	}
}
