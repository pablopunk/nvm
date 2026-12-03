package jobs

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/pablopunk/nvm/native/internal/platform/fake"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// reportedFailures runs one job whose function is fn and returns its history entry and how many failures reached the
// reporter.
func reportedFailures(t *testing.T, fn func(context.Context, Run) error) (HistoryEntry, int32) {
	t.Helper()
	var reports atomic.Int32
	sched, err := New(Config{Clock: fake.NewClock(), Reporter: safego.ReporterFunc(func(safego.Failure) string {
		reports.Add(1)
		return ""
	})})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sched.Close() })
	if err := sched.Register(Definition{ID: "x", Title: "X", Run: fn}); err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, sched: sched}
	if err := sched.RunNow("x"); err != nil {
		t.Fatal(err)
	}
	snap := h.awaitJob("x", func(s Snapshot) bool { return len(s.History) == 1 })
	return snap.History[0], reports.Load()
}

func TestExpectedFailureIsRecordedButNotReported(t *testing.T) {
	entry, reports := reportedFailures(t, func(context.Context, Run) error {
		return ExpectedFailure{Err: errors.New("offline")}
	})
	if entry.Outcome != OutcomeFailed || entry.Error != "offline" || reports != 0 {
		t.Fatalf("entry = %+v, reports = %d", entry, reports)
	}
}

func TestUnexpectedFailuresAndPanicsAreStillReported(t *testing.T) {
	cases := map[string]func(context.Context, Run) error{
		"error": func(context.Context, Run) error { return errBoom },
		"panic": func(context.Context, Run) error { panic("bug") },
	}
	for name, fn := range cases {
		t.Run(name, func(t *testing.T) {
			entry, reports := reportedFailures(t, fn)
			if entry.Outcome != OutcomeFailed || reports != 1 {
				t.Fatalf("entry = %+v, reports = %d", entry, reports)
			}
		})
	}
}
