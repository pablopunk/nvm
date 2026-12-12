package app

import (
	"errors"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// errSchedulesNotStarted refuses a schedule while the scheduler, or the file that keeps schedules, is not available.
var errSchedulesNotStarted = errors.New("scheduled runs are not available yet")

// schedulesSurface serves the extensions' run-time schedules from the book that startJobs builds. The manager is made
// before the scheduler runs, so the surface reads the book when a call arrives.
type schedulesSurface struct {
	p *App
}

func (s schedulesSurface) Set(extensionID, key string, schedule api.Schedule) error {
	if s.p.schedules == nil {
		return errSchedulesNotStarted
	}
	return s.p.schedules.Set(extensionID, key, schedule)
}

func (s schedulesSurface) Remove(extensionID, key string) (bool, error) {
	if s.p.schedules == nil {
		return false, nil
	}
	return s.p.schedules.Remove(extensionID, key)
}

func (s schedulesSurface) List(extensionID string) []api.ScheduleEntry {
	if s.p.schedules == nil {
		return nil
	}
	return s.p.schedules.List(extensionID)
}
