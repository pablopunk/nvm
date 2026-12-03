package jobs

import (
	"context"
	"slices"
	"testing"
	"time"
)

// scriptedJob is a job function whose runs follow a plan: "fail", "block" (until released, then succeed),
// "block-fail" (until released, then fail) or, when the plan is empty, succeed at once. Every run is reported.
type scriptedJob struct {
	runs    chan Run
	plan    chan string
	release chan struct{}
}

func newScriptedJob(plan ...string) *scriptedJob {
	job := &scriptedJob{runs: make(chan Run, 16), plan: make(chan string, 16), release: make(chan struct{}, 16)}
	for _, step := range plan {
		job.plan <- step
	}
	return job
}

func (j *scriptedJob) fn(_ context.Context, run Run) error {
	j.runs <- run
	step := ""
	select {
	case step = <-j.plan:
	default:
	}
	if step == "block" || step == "block-fail" {
		<-j.release
	}
	if step == "fail" || step == "block-fail" {
		return errBoom
	}
	return nil
}

func (j *scriptedJob) next(t *testing.T) Run {
	t.Helper()
	select {
	case run := <-j.runs:
		return run
	case <-time.After(watchdog):
		t.Fatal("no run started")
		return Run{}
	}
}

func (j *scriptedJob) none(t *testing.T) {
	t.Helper()
	time.Sleep(20 * time.Millisecond)
	select {
	case run := <-j.runs:
		t.Fatalf("unexpected run %q with %v", run.Reason, run.Payload)
	default:
	}
}

func paths(values ...string) Payload { return Payload{ChangedPaths: values} }

// TestThePendingRunSurvivesEveryGateUntilItStarts walks the interleavings of the backoff, the run budget, Run Now and
// trigger replacement: in each, the work asked for starts exactly once, after its gates, with every event it merged.
func TestThePendingRunSurvivesEveryGateUntilItStarts(t *testing.T) {
	cases := []struct {
		name string
		def  Definition
		plan []string
		walk func(t *testing.T, h *harness, job *scriptedJob)
	}{
		{
			name: "failure, event, Run Now succeeds, budget full",
			def:  Definition{Triggers: eventOn("poke", 0), Budget: Budget{MaxRuns: 2, Window: 10 * time.Second}},
			plan: []string{"fail", "block"},
			walk: func(t *testing.T, h *harness, job *scriptedJob) {
				start := h.clock.Now()
				h.sched.Emit("poke", nil)
				job.next(t)
				h.awaitJob("p", failed)
				h.sched.Emit("poke", paths("/a"))
				h.awaitQueued("p", func(p Payload) bool { return len(asPaths(p)) == 1 })
				h.clock.Advance(2 * time.Second)
				if err := h.sched.RunNow("p"); err != nil {
					t.Fatal(err)
				}
				if run := job.next(t); run.Reason != reasonEventPrefix+"poke" || !slices.Equal(asPaths(run.Payload), []string{"/a"}) {
					t.Fatalf("Run Now = %q with %v, want it to take the waiting event", run.Reason, run.Payload)
				}
				h.sched.Emit("poke", paths("/b"))
				h.awaitQueued("p", func(p Payload) bool { return slices.Equal(asPaths(p), []string{"/b"}) })
				job.release <- struct{}{}
				h.awaitJob("p", func(s Snapshot) bool { return s.QueuedUntil.Equal(start.Add(10 * time.Second)) })
				job.none(t)
				h.advanceWhenDue(8 * time.Second)
				if run := job.next(t); !slices.Equal(asPaths(run.Payload), []string{"/b"}) {
					t.Fatalf("run after the window = %v, want the event the budget held", run.Payload)
				}
			},
		},
		{
			name: "interval tick during the backoff, Run Now succeeds",
			def:  Definition{},
			plan: []string{"fail"},
			walk: func(t *testing.T, h *harness, job *scriptedJob) {
				if err := h.sched.RunNow("p"); err != nil {
					t.Fatal(err)
				}
				job.next(t)
				h.awaitJob("p", failed)
				if err := h.sched.start("p", ReasonInterval, nil, false); err != nil {
					t.Fatal(err)
				}
				h.awaitJob("p", func(s Snapshot) bool { return s.Status == StatusBackingOff && s.QueuedReason == ReasonInterval })
				if err := h.sched.RunNow("p"); err != nil {
					t.Fatal(err)
				}
				job.next(t)
				h.awaitJob("p", func(s Snapshot) bool {
					return s.Status == StatusSucceeded && s.QueuedReason == "" && s.QueuedUntil.IsZero()
				})
				h.clock.Advance(DefaultBackoffInitial)
				job.none(t)
			},
		},
		{
			name: "event during a run, the run fails, the retry carries the event",
			def:  Definition{Triggers: eventOn("poke", 0)},
			plan: []string{"block-fail"},
			walk: func(t *testing.T, h *harness, job *scriptedJob) {
				h.sched.Emit("poke", paths("/a"))
				job.next(t)
				h.sched.Emit("poke", paths("/b"))
				h.awaitQueued("p", func(p Payload) bool { return len(asPaths(p)) == 1 })
				job.release <- struct{}{}
				h.awaitJob("p", func(s Snapshot) bool { return s.Status == StatusBackingOff })
				job.none(t)
				h.advanceWhenDue(DefaultBackoffInitial)
				if run := job.next(t); run.Reason != reasonEventPrefix+"poke" || !slices.Equal(asPaths(run.Payload), []string{"/b"}) {
					t.Fatalf("retry = %q with %v, want the event that came during the failed run", run.Reason, run.Payload)
				}
			},
		},
		{
			name: "triggers replaced during the backoff",
			def:  Definition{Triggers: eventOn("poke", 0), Instance: "original"},
			plan: []string{"fail"},
			walk: func(t *testing.T, h *harness, job *scriptedJob) {
				h.sched.Emit("poke", nil)
				job.next(t)
				h.awaitJob("p", failed)
				h.sched.Emit("poke", paths("/a"))
				h.awaitQueued("p", func(p Payload) bool { return len(asPaths(p)) == 1 })
				mustRegister(t, h, Definition{ID: "p", Title: "P", Triggers: eventOn("poke", 0), Instance: "replacement", Run: job.fn})
				if snap := h.jobNamed("p"); snap.QueuedReason != "" || !snap.QueuedUntil.IsZero() {
					t.Fatalf("the replaced triggers' run still waits: %+v", snap)
				}
				h.clock.Advance(DefaultBackoffInitial)
				job.none(t)
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			job := newScriptedJob(c.plan...)
			def := c.def
			def.ID, def.Title, def.Run = "p", "P", job.fn
			mustRegister(t, h, def)
			c.walk(t, h, job)
		})
	}
}

// TestAChangedGateRecomputesWhenThePendingRunStarts changes each gate that holds a pending run, the budget by
// registering the job again and the backoff by Clear Error, and checks that the run starts at once instead of at the
// old deadline.
func TestAChangedGateRecomputesWhenThePendingRunStarts(t *testing.T) {
	t.Run("a larger budget", func(t *testing.T) {
		h := newHarness(t)
		job := newScriptedJob()
		def := Definition{ID: "p", Title: "P", Triggers: eventOn("poke", 0), Budget: Budget{MaxRuns: 1, Window: time.Hour}, Run: job.fn}
		mustRegister(t, h, def)
		h.sched.Emit("poke", nil)
		job.next(t)
		h.awaitJob("p", succeeded)
		h.sched.Emit("poke", paths("/a"))
		h.awaitJob("p", func(s Snapshot) bool { return !s.QueuedUntil.IsZero() })

		def.Budget.MaxRuns = 2
		mustRegister(t, h, def)
		if run := job.next(t); !slices.Equal(asPaths(run.Payload), []string{"/a"}) {
			t.Fatalf("run = %v, want the held event at once", run.Payload)
		}
	})
	t.Run("Clear Error", func(t *testing.T) {
		h := newHarness(t)
		job := newScriptedJob("fail")
		mustRegister(t, h, Definition{ID: "p", Title: "P", Triggers: eventOn("poke", 0), Run: job.fn})
		h.sched.Emit("poke", nil)
		job.next(t)
		h.awaitJob("p", failed)
		h.sched.Emit("poke", paths("/a"))
		h.awaitJob("p", func(s Snapshot) bool { return s.Status == StatusBackingOff })

		if err := h.sched.ClearError("p"); err != nil {
			t.Fatal(err)
		}
		if run := job.next(t); !slices.Equal(asPaths(run.Payload), []string{"/a"}) {
			t.Fatalf("run = %v, want the event the backoff held at once", run.Payload)
		}
	})
}
