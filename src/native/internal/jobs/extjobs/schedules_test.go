package extjobs

import (
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/jobs"
	"github.com/pablopunk/nvm/native/internal/store"
)

func newBook(t *testing.T, r *rig) *ScheduleBook {
	t.Helper()
	st, err := store.Open(r.files, r.clock, "/cfg/nvm", store.WithDebounce(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return NewScheduleBook(r.sched, func() Host { return r.host }, ScheduleDocument(st), nil)
}

func briefSchedule(paused bool) api.Schedule {
	return api.Schedule{
		Title:    "Prompt: brief",
		Triggers: []api.Trigger{{Type: api.TriggerSchedule, At: "09:30"}},
		Run:      api.ActionRef{ID: "run", Args: map[string]string{"id": "p1"}},
		Paused:   paused,
	}
}

func TestARegisteredScheduleRunsTheExtensionsActionAtItsTime(t *testing.T) {
	r := newRig(t)
	book := newBook(t, r)
	if err := book.Set(extensionID, "p1", briefSchedule(false)); err != nil {
		t.Fatal(err)
	}
	r.clock.AwaitTimerDueIn(30 * time.Minute)
	r.clock.Advance(30 * time.Minute)

	invocation := r.nextInvocation()
	if invocation.Ref.ID != "run" || invocation.Ref.Args["id"] != "p1" || invocation.Launch.Reason != "schedule" || invocation.Launch.Trigger == nil {
		t.Fatalf("invocation = %+v", invocation)
	}
	entries := book.List(extensionID)
	if len(entries) != 1 || entries[0].Key != "p1" || entries[0].NextRunAt.IsZero() {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestAPausedOrRemovedScheduleHasNoJob(t *testing.T) {
	r := newRig(t)
	book := newBook(t, r)
	id := scheduleJobID(extensionID, "p1")
	if err := book.Set(extensionID, "p1", briefSchedule(false)); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.job(id); !ok {
		t.Fatal("an active schedule must have a job")
	}
	if err := book.Set(extensionID, "p1", briefSchedule(true)); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.job(id); ok {
		t.Fatal("a paused schedule must not have a job")
	}
	if got := book.List(extensionID); len(got) != 1 || !got[0].Schedule.Paused {
		t.Fatalf("a paused schedule stays listed: %+v", got)
	}
	_ = book.Set(extensionID, "p1", briefSchedule(false))
	if !book.Remove(extensionID, "p1") || book.Remove(extensionID, "p1") {
		t.Fatal("Remove reports whether a schedule was there")
	}
	if _, ok := r.job(id); ok {
		t.Fatal("a removed schedule must not have a job")
	}
}

func TestSchedulesComeBackAfterARestartWithoutTheExtensionRunning(t *testing.T) {
	r := newRig(t)
	st, err := store.Open(r.files, r.clock, "/cfg/nvm", store.WithDebounce(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	first := NewScheduleBook(r.sched, func() Host { return r.host }, ScheduleDocument(st), nil)
	if err := first.Set(extensionID, "p1", briefSchedule(false)); err != nil {
		t.Fatal(err)
	}
	r.sched.Unregister(scheduleJobID(extensionID, "p1"))
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st, err = store.Open(r.files, r.clock, "/cfg/nvm", store.WithDebounce(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	second := NewScheduleBook(r.sched, func() Host { return r.host }, ScheduleDocument(st), nil)
	second.Restore()
	if _, ok := r.job(scheduleJobID(extensionID, "p1")); !ok {
		t.Fatal("Restore must register the saved schedule")
	}
}

func TestAnExtensionMayHoldOnlyMaxSchedulesAndInvalidOnesAreRefused(t *testing.T) {
	r := newRig(t)
	book := newBook(t, r)
	for index := range api.MaxSchedules {
		if err := book.Set(extensionID, string(rune('a'+index)), briefSchedule(true)); err != nil {
			t.Fatal(err)
		}
	}
	if err := book.Set(extensionID, "one-too-many", briefSchedule(true)); err == nil {
		t.Fatal("a schedule past the limit must be refused")
	}
	if err := book.Set(extensionID, "a", briefSchedule(true)); err != nil {
		t.Fatalf("replacing a held schedule is not past the limit: %v", err)
	}
	if err := book.Set(extensionID, "x", api.Schedule{}); err == nil {
		t.Fatal("an invalid schedule must be refused")
	}
}

func TestARunForAnExtensionThatIsGoneSkipsInsteadOfFailing(t *testing.T) {
	r := newRig(t)
	book := newBook(t, r)
	if err := book.Set("gone.extension", "p1", briefSchedule(false)); err != nil {
		t.Fatal(err)
	}
	if err := r.sched.RunNow(scheduleJobID("gone.extension", "p1")); err != nil {
		t.Fatal(err)
	}
	id := scheduleJobID("gone.extension", "p1")
	changes, cancel := r.sched.Subscribe()
	defer cancel()
	deadline := time.After(10 * time.Second)
	for {
		if snap, ok := r.job(id); ok && len(snap.History) == 1 {
			if snap.History[0].Outcome != jobs.OutcomeSkipped || snap.Failures != 0 {
				t.Fatalf("history = %+v, failures %d; a gone extension skips", snap.History, snap.Failures)
			}
			return
		}
		select {
		case <-changes:
		case <-deadline:
			t.Fatal("the run never finished")
		}
	}
}
