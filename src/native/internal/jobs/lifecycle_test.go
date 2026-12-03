package jobs

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestARetiredRunIsNeverRestoredAsTheLastRun(t *testing.T) {
	finished := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	r := newRecord(Definition{ID: "watch"}, JobState{History: []HistoryEntry{
		{Outcome: OutcomeFailed, Error: "context canceled", FinishedAt: finished.Add(time.Hour), Retired: true},
		{Outcome: OutcomeSucceeded, Reason: ReasonStartup, FinishedAt: finished},
	}})
	if r.lastOutcome != OutcomeSucceeded || r.lastError != "" || !r.lastFinished.Equal(finished) {
		t.Fatalf("last run = %s %q %v, want the job's own run", r.lastOutcome, r.lastError, r.lastFinished)
	}
}

func TestTheRetiredMarkSurvivesARestart(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	run.failOnCancel = true
	run.exitAfterCancel = make(chan struct{})
	def := continuousJob(run)
	mustRegister(t, h, def)
	awaitSignal(t, run.started, "first run")
	def.Triggers = append(def.Triggers, Trigger{Kind: TriggerEvent, Event: "restart"})
	mustRegister(t, h, def)
	awaitSignal(t, run.cancelled, "cancel of the old run")
	close(run.exitAfterCancel)
	awaitSignal(t, run.started, "replacement run")

	run.failOnCancel, run.exitAfterCancel = false, nil
	h.restart()
	mustRegister(t, h, def)
	history := h.jobNamed("watch").History
	if len(history) == 0 || !history[len(history)-1].Retired {
		t.Fatalf("history = %+v, want the retired run kept and marked", history)
	}
}

// gatedRun reports each run and returns what the test sends it.
type gatedRun struct {
	runs    chan Run
	results chan error
}

// newGatedRun makes a gated run that the test's cleanup releases before the harness closes the scheduler, so a failed
// test never leaves Close waiting on a run.
func newGatedRun(t *testing.T) gatedRun {
	g := gatedRun{runs: make(chan Run, 4), results: make(chan error, 8)}
	t.Cleanup(func() {
		for range 4 {
			g.results <- nil
		}
	})
	return g
}

// awaitQueuedReason waits until the run queued behind the running one has reason.
func (h *harness) awaitQueuedReason(id, reason string) {
	h.t.Helper()
	deadline := time.Now().Add(watchdog)
	for {
		h.sched.mu.Lock()
		pending := h.sched.jobs[id].pending
		h.sched.mu.Unlock()
		if pending != nil && pending.reason == reason {
			return
		}
		if time.Now().After(deadline) {
			h.t.Fatalf("no run queued with reason %q", reason)
		}
		time.Sleep(time.Millisecond)
	}
}

func (g gatedRun) fn(_ context.Context, run Run) error {
	g.runs <- run
	return <-g.results
}

func TestAQueuedRunNowCarriesAMergedEventAndSkipsTheBackoff(t *testing.T) {
	h := newHarness(t)
	run := newGatedRun(t)
	mustRegister(t, h, Definition{
		ID: "files", Title: "Files", Triggers: []Trigger{{Kind: TriggerEvent, Event: "files.changed"}},
		Backoff: Backoff{Initial: time.Hour, Max: time.Hour}, Run: run.fn,
	})
	if err := h.sched.RunNow("files"); err != nil {
		t.Fatal(err)
	}
	<-run.runs
	if err := h.sched.RunNow("files"); err != nil {
		t.Fatal(err)
	}
	h.sched.Emit("files.changed", Payload{ChangedPaths: []string{"/notes/a.md"}})
	h.awaitQueuedReason("files", "event:files.changed")
	run.results <- errors.New("boom")

	select {
	case queued := <-run.runs:
		paths, _ := queued.Payload[ChangedPaths].([]string)
		if queued.Reason != "event:files.changed" || len(paths) != 1 || paths[0] != "/notes/a.md" {
			t.Fatalf("queued run = %+v, want the file event with its path", queued)
		}
	case <-time.After(watchdog):
		t.Fatal("the queued Run Now waited out the backoff")
	}
	run.results <- nil
}

func TestAQueuedRunNowAloneRunsAsManual(t *testing.T) {
	h := newHarness(t)
	run := newGatedRun(t)
	mustRegister(t, h, Definition{ID: "files", Title: "Files", Backoff: Backoff{Initial: time.Hour, Max: time.Hour}, Run: run.fn})
	if err := h.sched.RunNow("files"); err != nil {
		t.Fatal(err)
	}
	<-run.runs
	if err := h.sched.RunNow("files"); err != nil {
		t.Fatal(err)
	}
	run.results <- errors.New("boom")
	if queued := <-run.runs; queued.Reason != ReasonManual {
		t.Fatalf("reason = %q, want manual", queued.Reason)
	}
	run.results <- nil
}

func TestAReclaimedIDShowsItsOwnLastRunNotTheRetiredOne(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	run.exitAfterCancel = make(chan struct{})
	mustRegister(t, h, continuousJob(run))
	awaitSignal(t, run.started, "first run")
	h.sched.Unregister("watch")
	awaitSignal(t, run.cancelled, "cancel")
	mustRegister(t, h, continuousJob(run))
	if snap := h.jobNamed("watch"); !snap.LastStarted.IsZero() || snap.LastReason != "" {
		t.Fatalf("reclaimed job shows the retired run: started %v, reason %q", snap.LastStarted, snap.LastReason)
	}
	close(run.exitAfterCancel)
	awaitSignal(t, run.started, "the reclaimed job's run")
}

// slowExit is a run that returns only when the test releases it, whatever its context says.
type slowExit struct {
	started chan struct{}
	release chan struct{}
}

func (r slowExit) fn(context.Context, Run) error {
	r.started <- struct{}{}
	<-r.release
	return errors.New("stopped late")
}

func TestCloseSavesARunThatReturnsWithinTheDrain(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	run.failOnCancel = true
	def := Definition{ID: "slow", Title: "Slow", Triggers: []Trigger{{Kind: TriggerStartup}}, Run: run.fn}
	mustRegister(t, h, def)
	awaitSignal(t, run.started, "run")
	h.restart()
	mustRegister(t, h, def)
	if history := h.jobNamed("slow").History; len(history) == 0 || history[0].Error != context.Canceled.Error() {
		t.Fatalf("history = %+v, want the run that returned while Close waited", history)
	}
}

func TestCloseSavesNothingForARunThatReturnsAfterTheDrain(t *testing.T) {
	h := newHarness(t)
	run := slowExit{started: make(chan struct{}, 1), release: make(chan struct{})}
	def := Definition{ID: "slow", Title: "Slow", Triggers: []Trigger{{Kind: TriggerStartup}}, Run: run.fn}
	mustRegister(t, h, def)
	<-run.started
	closed := make(chan error, 1)
	go func() { closed <- h.sched.Close() }()
	h.advanceWhenDue(closeDrain)
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
	close(run.release)
	time.Sleep(20 * time.Millisecond)
	if err := h.store.Close(); err != nil {
		t.Fatal(err)
	}
	h.open()
	mustRegister(t, h, Definition{ID: "slow", Title: "Slow", Run: run.fn})
	if history := h.jobNamed("slow").History; len(history) != 0 {
		t.Fatalf("history = %+v, want nothing written after the cutoff", history)
	}
}
