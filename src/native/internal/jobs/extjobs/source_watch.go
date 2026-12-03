package extjobs

import (
	"context"
	"slices"
	"time"

	"github.com/pablopunk/nvm/native/internal/jobs"
)

// A watch of a desktop event source is a continuous host job. A stopped source fails the run, and the scheduler
// restarts it after a backoff from sourceRestartFirst up to sourceRestartMax. Repeated quick stops halt the job until
// the user turns it on again.
const (
	sourceRestartFirst = time.Second
	sourceRestartMax   = time.Minute
	sourceHaltFailures = 5
	sourceHaltWithin   = 10 * time.Minute
)

// sourceWatchDefinition is the continuous host job that runs watch until it is cancelled or its source stops.
func sourceWatchDefinition(id, title string, watch func(context.Context) error) jobs.Definition {
	return jobs.Definition{
		ID:         id,
		Title:      title,
		Owner:      jobs.OwnerHost,
		Scope:      "apps",
		Continuous: true,
		Triggers:   []jobs.Trigger{{Kind: jobs.TriggerStartup}},
		Backoff:    jobs.Backoff{Initial: sourceRestartFirst, Max: sourceRestartMax},
		Halt:       jobs.HaltPolicy{Failures: sourceHaltFailures, Within: sourceHaltWithin},
		Run: func(ctx context.Context, _ jobs.Run) error {
			return watch(ctx)
		},
	}
}

// syncSourceWatch registers a source watch while it is wanted and removes it when it is not; forget then clears what
// the watch remembered, so the next subscription starts afresh. watching is the adapter's record of whether the watch
// is registered. The adapter's sync job is the only caller, so the watch follows the subscribers.
func (a *Adapter) syncSourceWatch(watching *bool, wanted bool, definition func() jobs.Definition, forget func()) {
	a.mu.Lock()
	running := *watching
	*watching = wanted
	a.mu.Unlock()
	switch {
	case wanted && !running:
		def := definition()
		if err := a.cfg.Registry.Register(def); err != nil {
			a.logWarn("extension.watch.register.failed", def.ID)
		}
	case !wanted && running:
		a.cfg.Registry.Unregister(definition().ID)
		if forget != nil {
			forget()
		}
	}
}

// sourceStopReason is the outcome of a watch whose source returned err: nil when ctx ended, else why it stopped.
func sourceStopReason(ctx context.Context, err, ended error) error {
	if ctx.Err() != nil {
		return nil
	}
	if err == nil {
		return ended
	}
	return err
}

// runnableSubscriberOf reports whether an enabled, unhalted extension job runs on one of events. The jobs of a
// failing extension keep their state but do not count: they cannot run until the extension answers again.
func runnableSubscriberOf(snapshots []jobs.Snapshot, failing map[string]bool, events ...string) bool {
	for _, snap := range snapshots {
		if snap.Owner != jobs.OwnerExtension || !snap.Enabled || snap.Halted != "" || failing[snap.Scope] {
			continue
		}
		for _, trigger := range snap.Triggers {
			if trigger.Kind == jobs.TriggerEvent && slices.Contains(events, trigger.Event) {
				return true
			}
		}
	}
	return false
}
