package extjobs

import (
	"context"
	"errors"

	"github.com/pablopunk/nvm/native/internal/jobs"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// FrontmostWatchJobID is the host job that watches the app in front. It is registered only while an enabled extension
// job runs on app.frontmost.changed, so nothing watches the desktop for an extension that does not listen. The ID is
// the one of the poll it replaced, so a user's choice to turn it off still holds.
const FrontmostWatchJobID = "frontmost.poll"

// errFrontmostSourceEnded is the failure of a source that stopped without saying why.
var errFrontmostSourceEnded = errors.New("the frontmost source stopped")

// frontmostWatchDefinition is the continuous job that follows the front app and emits app.frontmost.changed.
func (a *Adapter) frontmostWatchDefinition() jobs.Definition {
	return sourceWatchDefinition(FrontmostWatchJobID, "Frontmost App Watch", a.watchFrontmost)
}

// syncFrontmostWatch registers the watch while a runnable job listens and removes it when none does. Removing it
// cancels the watch and forgets the last app, so the next subscription starts with the app already in front. The
// adapter's sync job is the only caller, so the watch follows the subscribers.
func (a *Adapter) syncFrontmostWatch(wanted bool) {
	if a.cfg.FrontmostChanges == nil {
		return
	}
	a.syncSourceWatch(&a.frontmostWatching, wanted, a.frontmostWatchDefinition, a.forgetFrontmost)
}

func (a *Adapter) forgetFrontmost() {
	a.mu.Lock()
	a.frontmostLast = ""
	a.mu.Unlock()
}

// watchFrontmost follows the source until ctx ends. It returns nil when ctx ended and why the source stopped
// otherwise.
func (a *Adapter) watchFrontmost(ctx context.Context) error {
	err := a.cfg.FrontmostChanges.Watch(ctx, func(app platform.WindowApp) { a.emitWhenFrontmostChanged(ctx, app) })
	return sourceStopReason(ctx, err, errFrontmostSourceEnded)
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

// runnableFrontmostSubscriber reports whether an enabled, unhalted extension job runs on app.frontmost.changed.
func runnableFrontmostSubscriber(snapshots []jobs.Snapshot, failing map[string]bool) bool {
	return runnableSubscriberOf(snapshots, failing, FrontmostChangedEvent)
}
