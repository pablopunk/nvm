package jobs

import (
	"context"
	"errors"
	"testing"
	"time"
)

func alwaysOnInterval(st *stepper, halt HaltPolicy) Definition {
	return Definition{
		ID: "always", Title: "Always", AlwaysOn: true, Halt: halt,
		Triggers: []Trigger{{Kind: TriggerInterval, Every: time.Hour}},
		Run:      st.fn,
	}
}

func TestAlwaysOnJobRefusesToBeDisabledAndKeepsItsSchedule(t *testing.T) {
	h := newHarness(t)
	st := newStepper()
	mustRegister(t, h, alwaysOnInterval(st, HaltPolicy{}))

	if err := h.sched.SetEnabled("always", false); !errors.Is(err, ErrAlwaysOn) {
		t.Fatalf("disable: %v, want ErrAlwaysOn", err)
	}
	if err := h.sched.SetEnabled("always", true); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if snap := h.jobNamed("always"); !snap.Enabled || !snap.AlwaysOn || snap.Status == StatusDisabled {
		t.Fatalf("snapshot = %+v", snap)
	}
	h.advanceWhenDue(time.Hour)
	if run := h.nextRun(st); run.Reason != ReasonInterval {
		t.Fatalf("reason = %q", run.Reason)
	}
}

func TestAlwaysOnJobIgnoresAnOffSavedBeforeItBecameAlwaysOn(t *testing.T) {
	h := newHarness(t)
	st := newStepper()
	plain := alwaysOnInterval(st, HaltPolicy{})
	plain.AlwaysOn = false
	mustRegister(t, h, plain)
	if err := h.sched.SetEnabled("always", false); err != nil {
		t.Fatal(err)
	}

	h.restart()
	mustRegister(t, h, alwaysOnInterval(st, HaltPolicy{}))
	if snap := h.jobNamed("always"); !snap.Enabled || snap.Status == StatusDisabled {
		t.Fatalf("snapshot after restart = %+v", snap)
	}
	h.advanceWhenDue(time.Hour)
	h.nextRun(st)
}

func TestAlwaysOnJobBacksOffButNeverHalts(t *testing.T) {
	h := newHarness(t)
	st := newStepper()
	mustRegister(t, h, alwaysOnInterval(st, HaltPolicy{Failures: 2, Within: time.Hour}))
	for attempt := 1; attempt <= 3; attempt++ {
		st.results <- errBoom
		if err := h.sched.RunNow("always"); err != nil {
			t.Fatalf("attempt %d: %v", attempt, err)
		}
		h.nextRun(st)
		h.awaitJob("always", func(s Snapshot) bool { return len(s.History) == attempt })
	}
	snap := h.jobNamed("always")
	if snap.Halted != "" || snap.Status == StatusDisabled || snap.Consecutive != 3 || snap.BackoffUntil.IsZero() {
		t.Fatalf("snapshot after failures = %+v", snap)
	}
}

func TestOnlyHostJobsThatStartEnabledMayBeAlwaysOn(t *testing.T) {
	h := newHarness(t)
	noop := func(context.Context, Run) error { return nil }
	cases := map[string]Definition{
		"extension": {ID: "e", Title: "E", Owner: OwnerExtension, AlwaysOn: true, Run: noop},
		"disabled":  {ID: "d", Title: "D", AlwaysOn: true, StartDisabled: true, Run: noop},
	}
	for name, def := range cases {
		if err := h.sched.Register(def); !errors.Is(err, ErrInvalidDefinition) {
			t.Fatalf("%s: %v, want ErrInvalidDefinition", name, err)
		}
	}
}

func TestEnablingARunningJobKeepsItsTriggerDeadline(t *testing.T) {
	h := newHarness(t)
	st := newStepper()
	mustRegister(t, h, Definition{ID: "e", Title: "E", Triggers: []Trigger{{Kind: TriggerInterval, Every: time.Hour, Delay: 10 * time.Second}}, Run: st.fn})
	h.clock.AwaitTimerDueIn(10 * time.Second)
	h.clock.Advance(5 * time.Second)
	for range 3 {
		if err := h.sched.SetEnabled("e", true); err != nil {
			t.Fatal(err)
		}
	}
	h.advanceWhenDue(5 * time.Second)
	if run := h.nextRun(st); run.Reason != ReasonInterval {
		t.Fatalf("reason = %q", run.Reason)
	}
}

func TestAlwaysOnJobForgetsAHaltSavedBeforeItBecameAlwaysOn(t *testing.T) {
	h := newHarness(t)
	st := newStepper()
	plain := alwaysOnInterval(st, HaltPolicy{Failures: 1, Within: time.Hour})
	plain.AlwaysOn = false
	mustRegister(t, h, plain)
	st.results <- errBoom
	if err := h.sched.RunNow("always"); err != nil {
		t.Fatal(err)
	}
	h.nextRun(st)
	h.awaitJob("always", func(s Snapshot) bool { return s.Halted != "" })

	h.restart()
	mustRegister(t, h, alwaysOnInterval(st, HaltPolicy{Failures: 1, Within: time.Hour}))
	snap := h.jobNamed("always")
	if snap.Halted != "" || snap.Status == StatusDisabled || snap.Failures != 1 || len(snap.History) != 1 {
		t.Fatalf("snapshot after restart = %+v", snap)
	}
	h.advanceWhenDue(time.Hour)
	h.nextRun(st)
}
