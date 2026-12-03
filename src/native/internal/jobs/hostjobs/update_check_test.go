package hostjobs

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/jobs"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// checkSpy is an update check the test holds open: each check reports its start and waits for a release or its context.
type checkSpy struct {
	started  chan struct{}
	release  chan struct{}
	ended    chan error
	inFlight atomic.Int32
	overlap  atomic.Bool
}

func newCheckSpy() *checkSpy {
	return &checkSpy{started: make(chan struct{}, 8), release: make(chan struct{}, 8), ended: make(chan error, 8)}
}

func (c *checkSpy) check(ctx context.Context) error {
	if c.inFlight.Add(1) > 1 {
		c.overlap.Store(true)
	}
	defer c.inFlight.Add(-1)
	c.started <- struct{}{}
	select {
	case <-c.release:
		c.ended <- nil
		return nil
	case <-ctx.Done():
		c.ended <- ctx.Err()
		return ctx.Err()
	}
}

func newUpdateCheckScheduler(t *testing.T, clock *fake.Clock, check func(context.Context) error) *jobs.Scheduler {
	t.Helper()
	sched, err := jobs.New(jobs.Config{Clock: clock, Reporter: safego.ReporterFunc(func(safego.Failure) string { return "" })})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sched.Close() })
	if err := sched.Register(UpdateCheck(check)); err != nil {
		t.Fatal(err)
	}
	return sched
}

func awaitSignal[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(10 * time.Second):
		t.Fatalf("no %s", what)
		var zero T
		return zero
	}
}

func TestUpdateCheckRunsFifteenSecondsAfterStartThenEveryFourHours(t *testing.T) {
	clock := fake.NewClock()
	spy := newCheckSpy()
	sched := newUpdateCheckScheduler(t, clock, spy.check)

	clock.AwaitTimerDueIn(UpdateCheckDelay)
	if len(spy.started) != 0 {
		t.Fatal("a check ran before the startup delay")
	}
	clock.Advance(UpdateCheckDelay)
	awaitSignal(t, spy.started, "startup check")
	spy.release <- struct{}{}
	awaitFinished(t, sched, UpdateCheckID, 1)

	clock.AwaitTimerDueIn(UpdateCheckEvery)
	clock.Advance(UpdateCheckEvery)
	awaitSignal(t, spy.started, "interval check")
	spy.release <- struct{}{}
	awaitFinished(t, sched, UpdateCheckID, 2)

	snap := findJob(t, sched, UpdateCheckID)
	if snap.Title != "Update Check" || snap.Owner != jobs.OwnerHost || snap.Scope != "updates" || !snap.AlwaysOn {
		t.Fatalf("job identity = %+v", snap)
	}
	if len(snap.Triggers) != 1 || snap.Triggers[0].Every != UpdateCheckEvery || snap.Triggers[0].Delay != UpdateCheckDelay {
		t.Fatalf("triggers = %+v", snap.Triggers)
	}
}

// The interval counts from dispatch, not from when a check returns: a check slower than the period keeps the job, the
// tick that lands meanwhile is dropped, and the next check comes on the following tick.
func TestSlowUpdateCheckNeverOverlapsAndTheNextComesOnTheFollowingTick(t *testing.T) {
	clock := fake.NewClock()
	spy := newCheckSpy()
	sched := newUpdateCheckScheduler(t, clock, func(ctx context.Context) error {
		return spy.check(context.WithoutCancel(ctx))
	})
	clock.AwaitTimerDueIn(UpdateCheckDelay)
	clock.Advance(UpdateCheckDelay)
	awaitSignal(t, spy.started, "startup check")

	clock.AwaitTimerDueIn(UpdateCheckEvery)
	clock.Advance(UpdateCheckEvery)
	awaitTickHandled(t, sched, clock.Now().Add(UpdateCheckEvery))
	if !findJob(t, sched, UpdateCheckID).Running {
		t.Fatal("the slow check no longer holds the job")
	}
	spy.release <- struct{}{}
	awaitFinished(t, sched, UpdateCheckID, 1)
	if len(spy.started) != 0 || spy.overlap.Load() {
		t.Fatal("a tick started a check while the slow one ran")
	}

	clock.AwaitTimerDueIn(UpdateCheckEvery)
	clock.Advance(UpdateCheckEvery)
	awaitSignal(t, spy.started, "check on the following tick")
	spy.release <- struct{}{}
	awaitFinished(t, sched, UpdateCheckID, 2)
	if spy.overlap.Load() {
		t.Fatal("two checks overlapped")
	}
}

func TestUpdateCheckIsCancelledAtItsTimeout(t *testing.T) {
	clock := fake.NewClock()
	spy := newCheckSpy()
	sched := newUpdateCheckScheduler(t, clock, spy.check)
	clock.AwaitTimerDueIn(UpdateCheckDelay)
	clock.Advance(UpdateCheckDelay)
	awaitSignal(t, spy.started, "startup check")

	clock.AwaitTimerDueIn(UpdateCheckTimeout)
	clock.Advance(UpdateCheckTimeout)
	if err := awaitSignal(t, spy.ended, "end of the timed-out check"); err == nil {
		t.Fatal("the timed-out check was not cancelled")
	}
	awaitFinished(t, sched, UpdateCheckID, 1)
	if run := findJob(t, sched, UpdateCheckID).History[0]; run.Outcome != jobs.OutcomeFailed || run.Error == "" {
		t.Fatalf("timed-out run = %+v", run)
	}
}

func TestClosingTheSchedulerCancelsARunningUpdateCheck(t *testing.T) {
	clock := fake.NewClock()
	spy := newCheckSpy()
	sched := newUpdateCheckScheduler(t, clock, spy.check)
	clock.AwaitTimerDueIn(UpdateCheckDelay)
	clock.Advance(UpdateCheckDelay)
	awaitSignal(t, spy.started, "startup check")

	if err := sched.Close(); err != nil {
		t.Fatal(err)
	}
	if err := awaitSignal(t, spy.ended, "end of the cancelled check"); !errors.Is(err, context.Canceled) {
		t.Fatalf("check ended with %v, want cancellation", err)
	}
	clock.Advance(UpdateCheckEvery)
	if len(spy.started) != 0 {
		t.Fatal("a check started after the scheduler closed")
	}
}

func TestJobControlsCannotTurnAutomaticUpdateChecksOff(t *testing.T) {
	clock := fake.NewClock()
	sched := newUpdateCheckScheduler(t, clock, func(context.Context) error { return nil })
	if err := sched.SetEnabled(UpdateCheckID, false); !errors.Is(err, jobs.ErrAlwaysOn) {
		t.Fatalf("disable = %v, want ErrAlwaysOn", err)
	}
	if snap := findJob(t, sched, UpdateCheckID); !snap.Enabled || snap.Status == jobs.StatusDisabled {
		t.Fatalf("snapshot = %+v", snap)
	}
}

// awaitTickHandled waits until the update check's next run moved to next. The scheduler moves it only after it started
// or dropped the tick, so the tick's decision is made once this returns.
func awaitTickHandled(t *testing.T, sched *jobs.Scheduler, next time.Time) {
	t.Helper()
	changes, cancel := sched.Subscribe()
	defer cancel()
	deadline := time.After(10 * time.Second)
	for !findJob(t, sched, UpdateCheckID).NextRunAt.Equal(next) {
		select {
		case <-changes:
		case <-deadline:
			t.Fatalf("the tick was not handled; next run %v, want %v", findJob(t, sched, UpdateCheckID).NextRunAt, next)
		}
	}
}
