package hostjobs

import (
	"context"
	"time"

	"github.com/pablopunk/nvm/native/internal/features/clipboard"
	"github.com/pablopunk/nvm/native/internal/jobs"
)

// Clipboard image cleanup keeps the stored pictures that no history entry references. It runs thirty seconds after
// launch and then every night at 04:00 by the wall clock; a night the app was closed for is caught up at the next launch.
const (
	ClipboardImageCleanupID      = "clipboard.images.gc"
	ClipboardImageCleanupAt      = 4 * time.Hour
	ClipboardImageCleanupDelay   = 30 * time.Second
	ClipboardImageCleanupTimeout = 20 * time.Second
)

// ImageSweeper is what the cleanup needs from the picture store. clipboard.ImageStore satisfies it.
type ImageSweeper interface {
	GC(refs clipboard.GCRefs) clipboard.GCResult
}

// ClipboardImageCleanup returns the job definition. A sweep that the feature refuses (an untrusted history, a failed
// listing) deletes nothing and is not a failure of the job.
func ClipboardImageCleanup(images ImageSweeper, refs clipboard.GCRefs) jobs.Definition {
	return jobs.Definition{
		ID:    ClipboardImageCleanupID,
		Title: "Clipboard Image Cleanup",
		Owner: jobs.OwnerHost,
		Scope: "cache",
		Triggers: []jobs.Trigger{
			{Kind: jobs.TriggerStartup, Delay: ClipboardImageCleanupDelay},
			{Kind: jobs.TriggerSchedule, At: ClipboardImageCleanupAt},
		},
		Budget: jobs.Budget{Timeout: ClipboardImageCleanupTimeout},
		Run: func(_ context.Context, _ jobs.Run) error {
			images.GC(refs)
			return nil
		},
	}
}
