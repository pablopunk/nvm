package jobs

import (
	"context"
	"errors"
	"testing"
	"time"
)

// failOnce starts a continuous job whose first run fails, and waits until its retry is armed.
func failOnce(t *testing.T, h *harness, run *blockingRun) {
	t.Helper()
	run.failures <- errors.New("source stopped")
	mustRegister(t, h, continuousJob(run))
	awaitSignal(t, run.started, "first run")
	h.awaitJob("watch", func(s Snapshot) bool { return s.Status == StatusBackingOff })
}

func TestReenablingDuringBackoffRestartsTheContinuousJob(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	failOnce(t, h, run)

	if err := h.sched.SetEnabled("watch", false); err != nil {
		t.Fatal(err)
	}
	if err := h.sched.SetEnabled("watch", true); err != nil {
		t.Fatal(err)
	}
	h.awaitJob("watch", func(s Snapshot) bool { return s.Status == StatusBackingOff })
	h.advanceWhenDue(time.Second)
	awaitSignal(t, run.started, "restart after the backoff")
}

func TestReregisteringDuringBackoffKeepsTheNewRetry(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	failOnce(t, h, run)

	h.sched.Unregister("watch")
	failOnce(t, h, run)
	h.advanceWhenDue(time.Second)
	awaitSignal(t, run.started, "retry of the new registration")
}

func TestAStaleRetryNeitherRunsTheJobNorClearsTheNewRetry(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	failOnce(t, h, run)
	stale := h.installedGeneration("watch")

	if err := h.sched.SetEnabled("watch", false); err != nil {
		t.Fatal(err)
	}
	if err := h.sched.SetEnabled("watch", true); err != nil {
		t.Fatal(err)
	}
	h.awaitJob("watch", func(s Snapshot) bool { return s.Status == StatusBackingOff })
	current := h.installedGeneration("watch")
	h.sched.startForGeneration("watch", stale, ReasonRetry, nil)
	h.sched.mu.Lock()
	armed := h.sched.jobs["watch"].attemptStop != nil
	h.sched.mu.Unlock()
	if !armed || current == stale {
		t.Fatalf("new generation retry armed %v; generations equal %v", armed, current == stale)
	}
	select {
	case <-run.started:
		t.Fatal("a stale generation started the job")
	case <-time.After(20 * time.Millisecond):
	}
}

func TestARunQueuedByReplacedTriggersNeverStarts(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	def := Definition{ID: "front", Title: "Front", Triggers: []Trigger{{Kind: TriggerEvent, Event: "a"}}, Run: run.fn}
	mustRegister(t, h, def)
	h.sched.Emit("a", nil)
	awaitSignal(t, run.started, "first run")
	h.sched.Emit("a", nil)
	h.awaitQueuedRun("front")

	def.Triggers = []Trigger{{Kind: TriggerEvent, Event: "b"}}
	mustRegister(t, h, def)
	run.failures <- nil
	h.awaitJob("front", func(s Snapshot) bool { return !s.Running })
	select {
	case <-run.started:
		t.Fatal("the run queued by the replaced trigger started under the new one")
	case <-time.After(20 * time.Millisecond):
	}
}

// awaitQueuedRun waits until a run waits behind the running one.
func (h *harness) awaitQueuedRun(id string) {
	h.t.Helper()
	deadline := time.Now().Add(watchdog)
	for {
		h.sched.mu.Lock()
		queued := h.sched.jobs[id].pending != nil
		h.sched.mu.Unlock()
		if queued {
			return
		}
		if time.Now().After(deadline) {
			h.t.Fatal("no run was queued")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestARetiredRunThatFailsNeitherHaltsNorBlocksItsReplacement(t *testing.T) {
	for _, failure := range []string{"returns its context error", "returns its own error"} {
		t.Run(failure, func(t *testing.T) {
			h := newHarness(t)
			run := newBlockingRun()
			run.failOnCancel = failure == "returns its context error"
			if !run.failOnCancel {
				run.errorOnCancel = errors.New("cleanup failed")
			}
			run.exitAfterCancel = make(chan struct{})
			def := continuousJob(run)
			def.Halt = HaltPolicy{Failures: 1, Within: time.Hour}
			mustRegister(t, h, def)
			awaitSignal(t, run.started, "first run")

			def.Triggers = append(def.Triggers, Trigger{Kind: TriggerEvent, Event: "restart"})
			mustRegister(t, h, def)
			awaitSignal(t, run.cancelled, "cancel of the old run")
			close(run.exitAfterCancel)
			awaitSignal(t, run.started, "the replacement's run")
			if snap := h.jobNamed("watch"); snap.Halted != "" || snap.Consecutive != 0 || snap.Failures != 0 || !snap.Running {
				t.Fatalf("replacement = %+v, want it running and untouched by the retired run", snap)
			}
		})
	}
}

func TestAnIntervalTickDuringARetiringRunRunsWhenItExits(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	run.exitAfterCancel = make(chan struct{})
	def := continuousJob(run)
	mustRegister(t, h, def)
	awaitSignal(t, run.started, "first run")

	def.Triggers = []Trigger{{Kind: TriggerInterval, Every: time.Hour}}
	mustRegister(t, h, def)
	awaitSignal(t, run.cancelled, "cancel of the old run")
	h.advanceWhenDue(time.Hour)
	h.awaitQueuedRun("watch")
	close(run.exitAfterCancel)
	awaitSignal(t, run.started, "the tick's run")
}

func TestARetiredRunIsLoggedWithItsRealResultButNotCounted(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	run.failOnCancel = true
	run.exitAfterCancel = make(chan struct{})
	def := continuousJob(run)
	def.Halt = HaltPolicy{Failures: 1, Within: time.Hour}
	mustRegister(t, h, def)
	awaitSignal(t, run.started, "first run")

	def.Triggers = append(def.Triggers, Trigger{Kind: TriggerEvent, Event: "restart"})
	mustRegister(t, h, def)
	awaitSignal(t, run.cancelled, "cancel of the old run")
	close(run.exitAfterCancel)
	snap := h.awaitJob("watch", func(s Snapshot) bool { return len(s.History) == 1 })
	entry := snap.History[0]
	if entry.Outcome != OutcomeFailed || entry.Error != context.Canceled.Error() || entry.Reason != ReasonStartup {
		t.Fatalf("history entry = %+v, want the retired run's real result", entry)
	}
	if snap.Runs != 0 || snap.Failures != 0 || snap.Consecutive != 0 || snap.Halted != "" || snap.LastError != "" {
		t.Fatalf("job = %+v, want the retired run counted nowhere", snap)
	}
}
