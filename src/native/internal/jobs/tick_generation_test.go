package jobs

import (
	"context"
	"testing"
	"time"
)

// installedGeneration is the generation of the job's current triggers.
func (h *harness) installedGeneration(id string) *generation {
	h.sched.mu.Lock()
	defer h.sched.mu.Unlock()
	return h.sched.jobs[id].gen
}

// A tick of triggers that a re-registration with a new schedule replaced neither runs the job nor moves its next run.
func TestTickOfReplacedTriggersDoesNothing(t *testing.T) {
	h := newHarness(t)
	st := newStepper()
	def := Definition{ID: "g", Title: "G", Triggers: []Trigger{{Kind: TriggerInterval, Every: time.Hour}}, Run: st.fn}
	mustRegister(t, h, def)
	stale := h.installedGeneration("g")
	h.clock.Advance(10 * time.Minute)
	def.Triggers = []Trigger{{Kind: TriggerInterval, Every: 2 * time.Hour}}
	mustRegister(t, h, def)
	installed := h.jobNamed("g").NextRunAt

	h.sched.tick("g", time.Hour, stale)
	noRunStarted(t, st)
	if got := h.jobNamed("g").NextRunAt; !got.Equal(installed) {
		t.Fatalf("next run = %v, want the new triggers' %v", got, installed)
	}
}

// A run that fails at once and halts the job leaves no next run, whether its tick is still handling or already done.
func TestFastFailureThatHaltsLeavesNoNextRun(t *testing.T) {
	h := newHarness(t)
	failFast := func(context.Context, Run) error { return errBoom }
	mustRegister(t, h, Definition{
		ID: "f", Title: "F", Halt: HaltPolicy{Failures: 1, Within: time.Hour},
		Triggers: []Trigger{{Kind: TriggerInterval, Every: time.Hour}}, Run: failFast,
	})
	stale := h.installedGeneration("f")
	h.advanceWhenDue(time.Hour)
	h.awaitJob("f", func(s Snapshot) bool { return s.Halted != "" })

	h.sched.tick("f", time.Hour, stale)
	if snap := h.jobNamed("f"); !snap.NextRunAt.IsZero() || snap.Status != StatusDisabled || len(snap.History) != 1 {
		t.Fatalf("halted job = %+v", snap)
	}
}
