package jobs

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

// TestAnotherInstanceDropsTheEventsOfTheOneItReplaced keeps a debounced event across a refresh of the same instance,
// and drops it when the job is registered again for another instance with the same schedule.
func TestAnotherInstanceDropsTheEventsOfTheOneItReplaced(t *testing.T) {
	h := newHarness(t)
	st := newStepper()
	original, replacement := new(byte), new(byte)
	def := Definition{ID: "i", Title: "I", Triggers: eventOn("poke", 5*time.Second), Instance: original, Run: st.fn}
	mustRegister(t, h, def)

	h.sched.Emit("poke", Payload{ChangedPaths: []string{"/old"}})
	mustRegister(t, h, def)
	h.advanceWhenDue(5 * time.Second)
	if run := h.nextRun(st); !slices.Equal(run.Payload[ChangedPaths].([]string), []string{"/old"}) {
		t.Fatalf("a refresh of the same instance lost the event: %v", run.Payload)
	}
	h.awaitJob("i", succeeded)

	h.sched.Emit("poke", Payload{ChangedPaths: []string{"/meant-for-original"}})
	h.clock.AwaitTimerDueIn(5 * time.Second)
	def.Instance = replacement
	mustRegister(t, h, def)
	h.clock.Advance(5 * time.Second)
	time.Sleep(20 * time.Millisecond)
	noRunStarted(t, st)
}

// TestEventsKeptPastABackoffStayOlderThanEventsQueuedMeanwhile fails a run, keeps an event during the backoff, starts
// a Run Now that blocks while a newer event queues behind it, and lets the backoff end during that run: the next run
// lists the kept event first and carries the newer event's reason.
func TestEventsKeptPastABackoffStayOlderThanEventsQueuedMeanwhile(t *testing.T) {
	h := newHarness(t)
	runs := make(chan Run, 8)
	release := make(chan struct{})
	var started atomic.Int32
	fn := func(_ context.Context, run Run) error {
		runs <- run
		if started.Add(1) == 1 {
			return errBoom
		}
		if run.Reason == ReasonManual {
			<-release
		}
		return nil
	}
	triggers := []Trigger{{Kind: TriggerEvent, Event: "older"}, {Kind: TriggerEvent, Event: "newer"}}
	mustRegister(t, h, Definition{ID: "o", Title: "O", Triggers: triggers, Run: fn})
	h.sched.Emit("older", nil)
	<-runs
	h.awaitJob("o", failed)

	h.sched.Emit("older", Payload{ChangedPaths: []string{"/a"}})
	h.awaitDeferredPaths("o", 1)
	if err := h.sched.RunNow("o"); err != nil {
		t.Fatal(err)
	}
	if run := <-runs; run.Reason != ReasonManual {
		t.Fatalf("run = %q, want the Run Now", run.Reason)
	}
	h.sched.Emit("newer", Payload{ChangedPaths: []string{"/b"}})
	h.awaitQueued("o", func(p Payload) bool { return len(asPaths(p)) == 1 })
	h.advanceWhenDue(DefaultBackoffInitial)
	h.awaitQueued("o", func(p Payload) bool { return len(asPaths(p)) == 2 })
	close(release)

	select {
	case run := <-runs:
		if run.Reason != reasonEventPrefix+"newer" || !slices.Equal(asPaths(run.Payload), []string{"/a", "/b"}) {
			t.Fatalf("next run = %q with %v, want the newer reason and /a before /b", run.Reason, asPaths(run.Payload))
		}
	case <-time.After(watchdog):
		t.Fatal("the queued run never started")
	}
}

func asPaths(p Payload) []string {
	paths, _ := p[ChangedPaths].([]string)
	return paths
}

// TestARunNowThatSucceedsReleasesTheEventsKeptDuringTheBackoff keeps an event during a backoff, starts a Run Now that
// blocks while a newer event queues, and lets it succeed before the backoff would end: the next run carries the kept
// event first and the newer reason, and no retry runs later.
func TestARunNowThatSucceedsReleasesTheEventsKeptDuringTheBackoff(t *testing.T) {
	h := newHarness(t)
	runs := make(chan Run, 8)
	release := make(chan struct{})
	var started atomic.Int32
	fn := func(_ context.Context, run Run) error {
		runs <- run
		if started.Add(1) == 1 {
			return errBoom
		}
		if run.Reason == ReasonManual {
			<-release
		}
		return nil
	}
	triggers := []Trigger{{Kind: TriggerEvent, Event: "older"}, {Kind: TriggerEvent, Event: "newer"}}
	mustRegister(t, h, Definition{ID: "s", Title: "S", Triggers: triggers, Run: fn})
	h.sched.Emit("older", nil)
	<-runs
	h.awaitJob("s", failed)

	h.sched.Emit("older", Payload{ChangedPaths: []string{"/a"}})
	h.awaitDeferredPaths("s", 1)
	if err := h.sched.RunNow("s"); err != nil {
		t.Fatal(err)
	}
	<-runs
	h.sched.Emit("newer", Payload{ChangedPaths: []string{"/b"}})
	h.awaitQueued("s", func(p Payload) bool { return len(asPaths(p)) == 1 })
	close(release)

	select {
	case run := <-runs:
		if run.Reason != reasonEventPrefix+"newer" || !slices.Equal(asPaths(run.Payload), []string{"/a", "/b"}) {
			t.Fatalf("next run = %q with %v, want the newer reason and /a before /b", run.Reason, asPaths(run.Payload))
		}
	case <-time.After(watchdog):
		t.Fatal("the queued run never started")
	}
	h.awaitJob("s", succeeded)
	h.clock.Advance(DefaultBackoffInitial)
	time.Sleep(20 * time.Millisecond)
	select {
	case run := <-runs:
		t.Fatalf("the cancelled retry still ran: %q", run.Reason)
	default:
	}
}
