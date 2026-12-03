package hostjobs

import (
	"context"
	"time"

	"github.com/pablopunk/nvm/native/internal/jobs"
)

// The update check looks for a newer version 15 seconds after launch, so the palette opens before any network call,
// and then every four hours. The interval counts from when a check starts; a check still running when the next one
// falls due keeps the job, and that tick is dropped, so two checks never overlap.
const (
	UpdateCheckID      = "updates.check"
	UpdateCheckDelay   = 15 * time.Second
	UpdateCheckEvery   = 4 * time.Hour
	UpdateCheckTimeout = 2 * time.Minute
)

// UpdateCheck returns the job definition. check asks the updater once; it returns jobs.Skipped when another check or a
// download already holds the updater, and the failure of a check that could not reach the feed.
//
// The job is always on: the job list cannot turn automatic updates off, because no update preference exists for it to
// stand in for. A launch always checks at the delay, so a check missed while the app was closed is not caught up.
func UpdateCheck(check func(ctx context.Context) error) jobs.Definition {
	return jobs.Definition{
		ID:       UpdateCheckID,
		Title:    "Update Check",
		Owner:    jobs.OwnerHost,
		Scope:    "updates",
		AlwaysOn: true,
		Triggers: []jobs.Trigger{{
			Kind:   jobs.TriggerInterval,
			Every:  UpdateCheckEvery,
			Delay:  UpdateCheckDelay,
			Missed: jobs.MissedSkip,
		}},
		Budget: jobs.Budget{Timeout: UpdateCheckTimeout},
		Run: func(ctx context.Context, _ jobs.Run) error {
			return check(ctx)
		},
	}
}
