package extjobs

import (
	"context"
	"errors"
	"time"

	"github.com/pablopunk/nvm/native/internal/jobs"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// FrontmostWatchJobID is the host job that watches the app in front. It is registered only while an enabled extension
// job runs on app.frontmost.changed, so nothing watches the desktop for an extension that does not listen. The ID is
// the one of the poll it replaced, so a user's choice to turn it off still holds.
const FrontmostWatchJobID = "frontmost.poll"

// A stopped source fails the run, and the scheduler restarts it after a backoff from frontmostRestartFirst up to
// frontmostRestartMax. Repeated quick stops halt the job until the user turns it on again.
const (
	frontmostRestartFirst = time.Second
	frontmostRestartMax   = time.Minute
	frontmostHaltFailures = 5
	frontmostHaltWithin   = 10 * time.Minute
)

// errFrontmostSourceEnded is the failure of a source that stopped without saying why.
var errFrontmostSourceEnded = errors.New("the frontmost source stopped")

// frontmostWatchDefinition is the continuous job that follows the front app and emits app.frontmost.changed.
func (a *Adapter) frontmostWatchDefinition() jobs.Definition {
	return jobs.Definition{
		ID:         FrontmostWatchJobID,
		Title:      "Frontmost App Watch",
		Owner:      jobs.OwnerHost,
		Scope:      "apps",
		Continuous: true,
		Triggers:   []jobs.Trigger{{Kind: jobs.TriggerStartup}},
		Backoff:    jobs.Backoff{Initial: frontmostRestartFirst, Max: frontmostRestartMax},
		Halt:       jobs.HaltPolicy{Failures: frontmostHaltFailures, Within: frontmostHaltWithin},
		Run: func(ctx context.Context, _ jobs.Run) error {
			return a.watchFrontmost(ctx)
		},
	}
}

// syncFrontmostWatch registers the watch while a runnable job listens and removes it when none does. Removing it
// cancels the watch and forgets the last app, so the next subscription starts with the app already in front. The
// adapter's sync job is the only caller, so the watch follows the subscribers.
func (a *Adapter) syncFrontmostWatch(wanted bool) {
	if a.cfg.FrontmostChanges == nil {
		return
	}
	a.mu.Lock()
	running := a.frontmostWatching
	a.frontmostWatching = wanted
	a.mu.Unlock()
	switch {
	case wanted && !running:
		if err := a.cfg.Registry.Register(a.frontmostWatchDefinition()); err != nil {
			a.logWarn("extension.frontmost.register.failed", FrontmostWatchJobID)
		}
	case !wanted && running:
		a.cfg.Registry.Unregister(FrontmostWatchJobID)
		a.mu.Lock()
		a.frontmostLast = ""
		a.mu.Unlock()
	}
}

// watchFrontmost follows the source until ctx ends. It returns nil when ctx ended and why the source stopped
// otherwise.
func (a *Adapter) watchFrontmost(ctx context.Context) error {
	err := a.cfg.FrontmostChanges.Watch(ctx, func(app platform.WindowApp) { a.emitWhenFrontmostChanged(ctx, app) })
	if ctx.Err() != nil {
		return nil
	}
	if err == nil {
		return errFrontmostSourceEnded
	}
	return err
}

// emitWhenFrontmostChanged emits app.frontmost.changed for the first app a subscription sees and then only when the
// app differs from the last one, also across restarts of the source. A cancelled watch emits nothing: the scheduler
// checks ctx under the lock it cancels the run with, and the last app moves only when the scheduler accepted the event,
// so a refused emit never hides the same app from the next subscription.
func (a *Adapter) emitWhenFrontmostChanged(ctx context.Context, app platform.WindowApp) {
	current := frontmostIdentity(app)
	a.mu.Lock()
	defer a.mu.Unlock()
	if current == "" || current == a.frontmostLast {
		return
	}
	if a.cfg.Registry.EmitFor(ctx, FrontmostChangedEvent, nil) {
		a.frontmostLast = current
	}
}

// frontmostIdentity names an app by bundle ID, then by name, or "" when it has neither.
func frontmostIdentity(app platform.WindowApp) string {
	if app.BundleID != "" {
		return app.BundleID
	}
	return app.Name
}

// runnableFrontmostSubscriber reports whether an enabled, unhalted extension job runs on app.frontmost.changed. The
// jobs of a failing extension keep their state but do not count: they cannot run until the extension answers again.
func runnableFrontmostSubscriber(snapshots []jobs.Snapshot, failing map[string]bool) bool {
	for _, snap := range snapshots {
		if snap.Owner != jobs.OwnerExtension || !snap.Enabled || snap.Halted != "" || failing[snap.Scope] {
			continue
		}
		for _, trigger := range snap.Triggers {
			if trigger.Kind == jobs.TriggerEvent && trigger.Event == FrontmostChangedEvent {
				return true
			}
		}
	}
	return false
}
