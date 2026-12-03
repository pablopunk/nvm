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

func TestAQueuedRunNowStaysManualAndSkipsTheBackoff(t *testing.T) {
	h := newHarness(t)
	run := newBlockingRun()
	mustRegister(t, h, Definition{
		ID: "front", Title: "Front", Triggers: []Trigger{{Kind: TriggerEvent, Event: "a"}},
		Backoff: Backoff{Initial: time.Hour, Max: time.Hour}, Run: run.fn,
	})
	h.sched.Emit("a", nil)
	awaitSignal(t, run.started, "first run")
	if err := h.sched.RunNow("front"); err != nil {
		t.Fatal(err)
	}
	h.sched.Emit("a", nil)
	h.awaitQueuedRun("front")
	run.failures <- errors.New("boom")
	awaitSignal(t, run.started, "the queued Run Now, despite the backoff")
	if snap := h.jobNamed("front"); snap.LastReason != ReasonManual {
		t.Fatalf("reason = %q, want the manual run", snap.LastReason)
	}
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
