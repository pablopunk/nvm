package jobs

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRegisteringAnUnchangedJobKeepsItsPendingEvent(t *testing.T) {
	h := newHarness(t)
	st := newStepper()
	def := Definition{
		ID: "front", Title: "Front",
		Triggers: []Trigger{{Kind: TriggerEvent, Event: "app.frontmost.changed", Debounce: 2 * time.Second}},
		Run:      st.fn,
	}
	mustRegister(t, h, def)
	h.sched.Emit("app.frontmost.changed", nil)
	h.clock.Advance(time.Second)
	mustRegister(t, h, def)
	h.clock.Advance(time.Second)
	if run := h.nextRun(st); run.Reason != "event:app.frontmost.changed" {
		t.Fatalf("reason = %q", run.Reason)
	}
}

func TestRegisteringChangedTriggersReinstallsTheJob(t *testing.T) {
	h := newHarness(t)
	st := newStepper()
	def := Definition{ID: "front", Title: "Front", Triggers: []Trigger{{Kind: TriggerEvent, Event: "a", Debounce: time.Second}}, Run: st.fn}
	mustRegister(t, h, def)
	h.sched.Emit("a", nil)
	def.Triggers = []Trigger{{Kind: TriggerEvent, Event: "b", Debounce: time.Second}}
	mustRegister(t, h, def)
	h.clock.Advance(time.Second)
	noRunStarted(t, st)
}

// blockingRun reports each start and holds the run until its context ends, or returns the next queued failure.
type blockingRun struct {
	started   chan struct{}
	failures  chan error
	cancelled chan struct{}
	// exitAfterCancel, when set, holds a cancelled run until it is closed, as a slow watch would.
	exitAfterCancel chan struct{}
	// failOnCancel makes a cancelled run return its context's error, as a run that reports its cancellation does;
	// errorOnCancel makes it return that error instead.
	failOnCancel  bool
	errorOnCancel error
}

func newBlockingRun() *blockingRun {
	return &blockingRun{started: make(chan struct{}, 8), failures: make(chan error, 8), cancelled: make(chan struct{}, 8)}
}

func (b *blockingRun) fn(ctx context.Context, _ Run) error {
	b.started <- struct{}{}
	select {
	case err := <-b.failures:
		return err
	case <-ctx.Done():
		b.cancelled <- struct{}{}
		if b.exitAfterCancel != nil {
			<-b.exitAfterCancel
		}
		if b.failOnCancel {
			return ctx.Err()
		}
		return b.errorOnCancel
	}
}

func awaitSignal(t *testing.T, ch chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(watchdog):
		t.Fatalf("no %s", what)
	}
}

func continuousJob(run *blockingRun) Definition {
	return Definition{
		ID: "watch", Title: "Watch", Continuous: true,
		Triggers: []Trigger{{Kind: TriggerStartup}},
		Backoff:  Backoff{Initial: time.Second, Max: time.Minute},
		Budget:   Budget{Timeout: time.Second},
		Run:      run.fn,
	}
}

func TestContinuousRunOutlivesItsBudgetAndStopsWhenTurnedOff(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	mustRegister(t, h, continuousJob(run))
	awaitSignal(t, run.started, "start")
	h.clock.Advance(time.Hour)
	if snap := h.jobNamed("watch"); !snap.Running {
		t.Fatalf("status %s, want the run to last past its budget", snap.Status)
	}
	if err := h.sched.SetEnabled("watch", false); err != nil {
		t.Fatal(err)
	}
	awaitSignal(t, run.cancelled, "cancel on disable")
	if err := h.sched.SetEnabled("watch", true); err != nil {
		t.Fatal(err)
	}
	awaitSignal(t, run.started, "start after enable")
	h.sched.Unregister("watch")
	awaitSignal(t, run.cancelled, "cancel on unregister")
}

func TestFailedContinuousRunStartsAgainAfterItsBackoff(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	run.failures <- errors.New("source stopped")
	mustRegister(t, h, continuousJob(run))
	awaitSignal(t, run.started, "start")
	h.awaitJob("watch", func(s Snapshot) bool { return s.Status == StatusBackingOff })
	h.advanceWhenDue(time.Second)
	awaitSignal(t, run.started, "restart after backoff")
	if snap := h.jobNamed("watch"); snap.LastError != "source stopped" {
		t.Fatalf("last error %q", snap.LastError)
	}
}

func TestARemovedRunHoldsItsJobUntilItReturns(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	run.exitAfterCancel = make(chan struct{})
	mustRegister(t, h, continuousJob(run))
	awaitSignal(t, run.started, "first run")
	h.sched.Unregister("watch")
	awaitSignal(t, run.cancelled, "cancel of the first run")
	if h.sched.Has("watch") {
		t.Fatal("a removed job is still listed while its run returns")
	}
	mustRegister(t, h, continuousJob(run))
	select {
	case <-run.started:
		t.Fatal("the replacement started while the removed run still held the job")
	case <-time.After(20 * time.Millisecond):
	}

	close(run.exitAfterCancel)
	awaitSignal(t, run.started, "replacement run after the old one returned")
	h.awaitJob("watch", func(s Snapshot) bool { return s.Running })
	time.Sleep(20 * time.Millisecond)
	select {
	case <-run.cancelled:
		t.Fatal("the old run's finish cancelled its replacement")
	default:
	}
	if snap := h.jobNamed("watch"); !snap.Running || snap.Runs != 0 {
		t.Fatalf("replacement = %+v, want it running and the old result dropped", snap)
	}
}

func TestRunNowRefusesARunningContinuousJob(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	mustRegister(t, h, continuousJob(run))
	awaitSignal(t, run.started, "start")
	if err := h.sched.RunNow("watch"); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("RunNow = %v, want ErrAlreadyRunning", err)
	}
	h.sched.Unregister("watch")
	awaitSignal(t, run.cancelled, "cancel")
	select {
	case <-run.started:
		t.Fatal("the refused run was queued and started")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestAFailureAfterAHealthyContinuousRunStartsANewStreak(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	mustRegister(t, h, continuousJob(run))
	for _, wait := range []time.Duration{time.Second, 2 * time.Second} {
		awaitSignal(t, run.started, "quick run")
		run.failures <- errors.New("source stopped")
		h.awaitJob("watch", func(s Snapshot) bool { return s.Status == StatusBackingOff })
		h.advanceWhenDue(wait)
	}
	awaitSignal(t, run.started, "healthy run")
	h.clock.Advance(ContinuousHealthyRun)
	run.failures <- errors.New("source stopped")
	snap := h.awaitJob("watch", func(s Snapshot) bool { return s.Status == StatusBackingOff })
	if snap.Consecutive != 1 || snap.BackoffUntil.Sub(h.clock.Now()) != time.Second {
		t.Fatalf("streak %d, backoff %v: want a new streak at the first backoff", snap.Consecutive, snap.BackoffUntil.Sub(h.clock.Now()))
	}
}

func TestEnablingAHaltedJobForgetsItsFailureWindow(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	def := continuousJob(run)
	def.Halt = HaltPolicy{Failures: 2, Within: time.Hour}
	mustRegister(t, h, def)
	awaitSignal(t, run.started, "first run")
	run.failures <- errors.New("source stopped")
	h.awaitJob("watch", func(s Snapshot) bool { return s.Status == StatusBackingOff })
	h.advanceWhenDue(time.Second)
	awaitSignal(t, run.started, "second run")
	run.failures <- errors.New("source stopped")
	h.awaitJob("watch", func(s Snapshot) bool { return s.Halted != "" })

	if err := h.sched.SetEnabled("watch", true); err != nil {
		t.Fatal(err)
	}
	awaitSignal(t, run.started, "run after enable")
	run.failures <- errors.New("source stopped")
	snap := h.awaitJob("watch", func(s Snapshot) bool { return s.Status == StatusBackingOff })
	if snap.Halted != "" || snap.Consecutive != 1 {
		t.Fatalf("halted %q, streak %d: one failure after enabling halted the job again", snap.Halted, snap.Consecutive)
	}
}

func TestEmitForACancelledContextRunsNothing(t *testing.T) {
	h := newHarness(t)
	st := newStepper()
	mustRegister(t, h, Definition{ID: "front", Title: "Front", Triggers: []Trigger{{Kind: TriggerEvent, Event: "a"}}, Run: st.fn})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if h.sched.EmitFor(ctx, "a", nil) {
		t.Fatal("a cancelled emit was accepted")
	}
	noRunStarted(t, st)
	if !h.sched.EmitFor(context.Background(), "a", nil) {
		t.Fatal("a live emit was refused")
	}
	h.nextRun(st)
}

func TestANewScheduleRestartsARunningContinuousJob(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	def := continuousJob(run)
	mustRegister(t, h, def)
	awaitSignal(t, run.started, "first run")

	mustRegister(t, h, def)
	select {
	case <-run.cancelled:
		t.Fatal("the same schedule cancelled the run")
	case <-time.After(20 * time.Millisecond):
	}

	def.Triggers = append(def.Triggers, Trigger{Kind: TriggerEvent, Event: "restart"})
	mustRegister(t, h, def)
	awaitSignal(t, run.cancelled, "cancel of the old run")
	awaitSignal(t, run.started, "run of the new schedule")
	if snap := h.jobNamed("watch"); !snap.Running {
		t.Fatalf("job = %+v, want the new run running", snap)
	}
}
