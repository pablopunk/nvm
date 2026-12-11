package api

import (
	"errors"
	"fmt"
	"time"
)

// Limits on the schedules an extension registers at run time.
const (
	// MaxSchedules is how many schedules one extension may hold. Setting a new key past it is refused.
	MaxSchedules = 32
	// MaxScheduleTriggers is how many triggers one schedule may have, such as 08:00 and 18:00.
	MaxScheduleTriggers = 8
)

// Schedule is a recurring run of one of the extension's own actions, which the extension registers from data it holds
// itself, such as the prompts a user wrote. It is the run-time form of a command's declared triggers: the host owns the
// timing, the missed runs after a sleep or a quit, no-overlap, backoff and halting, and lists the run among the
// background jobs with the extension as its owner. Each run calls RunAction with Run as the invocation's ref and a
// launch context whose Reason is "schedule" (or "interval" for an interval trigger) and whose Trigger is the one that
// fired. The host keeps schedules across restarts, so a run happens without the extension having been opened.
type Schedule struct {
	// Title names the run in the background jobs list.
	Title string `json:"title"`
	// Triggers say when it runs: each is a schedule trigger (a time of day on some days) or an interval trigger.
	Triggers []Trigger `json:"triggers"`
	// Run is the action to run, with the arguments that tell it which schedule it serves.
	Run ActionRef `json:"run"`
	// Paused keeps the schedule registered but off: it has no next run until it is set again unpaused.
	Paused bool `json:"paused,omitempty"`
}

// ScheduleEntry is a registered schedule with what the host knows of its runs. NextRunAt is the zero time while it is
// paused.
type ScheduleEntry struct {
	Key        string    `json:"key"`
	Schedule   Schedule  `json:"schedule"`
	NextRunAt  time.Time `json:"nextRunAt"`
	LastRunAt  time.Time `json:"lastRunAt"`
	LastError  string    `json:"lastError,omitempty"`
	Running    bool      `json:"running,omitempty"`
}

// Schedules registers recurring runs of the extension's own actions. It needs the jobs declaration. Keys are at most
// ScheduleKeyLimit bytes, and an extension holds at most MaxSchedules of them.
type Schedules interface {
	// Set registers the schedule under key, or replaces the one there and keeps its run history. A schedule that
	// does not validate is refused with the reason.
	Set(key string, schedule Schedule) error
	// Remove drops the schedule under key and reports whether there was one.
	Remove(key string) (bool, error)
	// List returns the extension's schedules in key order.
	List() ([]ScheduleEntry, error)
}

// Validate checks that a schedule has a title, an action, and between one and MaxScheduleTriggers valid triggers of
// the kinds a schedule runs on.
func (s Schedule) Validate() error {
	if s.Title == "" {
		return errors.New("a schedule needs a title")
	}
	if s.Run.ID == "" {
		return errors.New("a schedule needs an action to run")
	}
	if len(s.Triggers) == 0 || len(s.Triggers) > MaxScheduleTriggers {
		return fmt.Errorf("a schedule needs between one and %d triggers", MaxScheduleTriggers)
	}
	for _, trigger := range s.Triggers {
		if trigger.Type != TriggerSchedule && trigger.Type != TriggerInterval {
			return fmt.Errorf("a schedule runs on schedule and interval triggers, not %q", trigger.Type)
		}
		if err := trigger.Validate(); err != nil {
			return err
		}
	}
	return nil
}
