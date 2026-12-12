package services

import (
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

type fakeScheduleSurface struct {
	set     map[string]api.Schedule
	removed []string
}

func (f *fakeScheduleSurface) Set(extensionID, key string, schedule api.Schedule) error {
	if f.set == nil {
		f.set = map[string]api.Schedule{}
	}
	f.set[extensionID+"/"+key] = schedule
	return nil
}

func (f *fakeScheduleSurface) Remove(extensionID, key string) (bool, error) {
	f.removed = append(f.removed, extensionID+"/"+key)
	return true, nil
}

func (f *fakeScheduleSurface) List(string) []api.ScheduleEntry { return nil }

func validSchedule() api.Schedule {
	return api.Schedule{
		Title:    "Morning brief",
		Triggers: []api.Trigger{{Type: api.TriggerSchedule, At: "08:30", Days: api.Weekdays()}},
		Run:      api.ActionRef{ID: "brief", Args: map[string]string{"id": "p1"}},
	}
}

func TestSchedulesSetNeedsTheJobsDeclarationAndActsForTheCaller(t *testing.T) {
	_, deps := newDesktopHost(t)
	surface := &fakeScheduleSurface{}
	deps.Schedules = surface
	args := protocol.ScheduleSetArgs{Key: "p1", Schedule: validSchedule()}

	requireCode(t, serve(t, desktopHandler(t, deps), protocol.ServiceSchedules, protocol.OpSet, args), api.CodePermission, "jobs")
	h := desktopHandler(t, deps, api.CapabilityJobs)
	mustOK(t, serve(t, h, protocol.ServiceSchedules, protocol.OpSet, args))
	if _, ok := surface.set[h.manifest.ID+"/p1"]; !ok || len(surface.set) != 1 {
		t.Fatalf("schedules = %+v, want one under the caller's own id", surface.set)
	}
	mustOK(t, serve(t, h, protocol.ServiceSchedules, protocol.OpRemove, protocol.ScheduleKeyArgs{Key: "p1"}))
	if len(surface.removed) != 1 || surface.removed[0] != h.manifest.ID+"/p1" {
		t.Fatalf("removed = %+v", surface.removed)
	}
}

func TestSchedulesRefuseWhatTheAPIRefuses(t *testing.T) {
	_, deps := newDesktopHost(t)
	deps.Schedules = &fakeScheduleSurface{}
	h := desktopHandler(t, deps, api.CapabilityJobs)
	bad := validSchedule()
	bad.Triggers = []api.Trigger{{Type: api.TriggerClipboardChanged}}
	requireCode(t, serve(t, h, protocol.ServiceSchedules, protocol.OpSet, protocol.ScheduleSetArgs{Key: "p1", Schedule: bad}), api.CodeInvalid, "triggers")
	requireCode(t, serve(t, h, protocol.ServiceSchedules, protocol.OpSet, protocol.ScheduleSetArgs{Key: "", Schedule: validSchedule()}), api.CodeInvalid, "key")
}

func TestSchedulesAreUnavailableWithoutAHostSurface(t *testing.T) {
	_, deps := newDesktopHost(t)
	h := desktopHandler(t, deps, api.CapabilityJobs)
	requireCode(t, serve(t, h, protocol.ServiceSchedules, protocol.OpList, nil), api.CodeUnavailable, "schedules")
}
