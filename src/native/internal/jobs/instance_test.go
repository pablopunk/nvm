package jobs

import (
	"slices"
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

func asPaths(p Payload) []string {
	paths, _ := p[ChangedPaths].([]string)
	return paths
}
