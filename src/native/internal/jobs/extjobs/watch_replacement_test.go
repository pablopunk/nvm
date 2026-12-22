package extjobs

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/platform"
	"github.com/pablopunk/nvm/native/internal/platform/testpath"
)

func watchOf(t *testing.T, command api.Command) fileWatch {
	t.Helper()
	_, watches := mapTriggers(jobIDFor(extensionID, command.ID), command.Triggers, homeFolder, triggerGate{})
	if len(watches) != 1 {
		t.Fatalf("watches = %+v, want one", watches)
	}
	return watches[0]
}

// TestAnEventOfAReplacedWatchNeverReachesTheTriggerInItsPlace moves a files.changed trigger to another folder at the
// same position while the old watch still holds an event. The command hears only of the new folder.
func TestAnEventOfAReplacedWatchNeverReachesTheTriggerInItsPlace(t *testing.T) {
	r := newRig(t)
	oldRoot, newRoot := testpath.Abs("old"), testpath.Abs("new")
	for _, root := range []string{oldRoot, newRoot} {
		if err := r.files.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	watching := func(root string) api.Command {
		return viewCommand("shots", api.Trigger{Type: api.TriggerFilesChanged, Roots: []string{root}})
	}
	r.sync(watching(oldRoot))
	replaced := watchOf(t, watching(oldRoot))
	r.sync(watching(newRoot))

	buffered := platform.Event{Op: platform.EventCreate, Path: filepath.Join(oldRoot, "a.png")}
	// The old watch forwards just before its cancellation reaches it.
	r.adapter.forwardFileEvent(context.Background(), replaced, oldRoot, buffered)
	mustWrite(t, r.files, filepath.Join(newRoot, "b.png"))

	launch := r.nextInvocation().Launch
	if want := []string{filepath.Join(newRoot, "b.png")}; !slices.Equal(launch.ChangedPaths, want) {
		t.Fatalf("changed paths = %v, want %v", launch.ChangedPaths, want)
	}
	if launch.Trigger == nil || !slices.Equal(launch.Trigger.Roots, []string{newRoot}) {
		t.Fatalf("trigger = %+v, want the one watching %s", launch.Trigger, newRoot)
	}
}

// TestACancelledWatchForwardsNothing drops what a watch had buffered when it was cancelled, even while a trigger with
// the same configuration is registered.
func TestACancelledWatchForwardsNothing(t *testing.T) {
	r := newRig(t)
	if err := r.files.MkdirAll(watchedRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	command := viewCommand("shots", api.Trigger{Type: api.TriggerFilesChanged, Roots: []string{watchedRoot}})
	r.sync(command)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	r.adapter.forwardFileEvent(cancelled, watchOf(t, command), watchedRoot, platform.Event{Op: platform.EventCreate, Path: filepath.Join(watchedRoot, "stale.png")})
	mustWrite(t, r.files, filepath.Join(watchedRoot, "fresh.png"))
	if got, want := r.nextInvocation().Launch.ChangedPaths, []string{filepath.Join(watchedRoot, "fresh.png")}; !slices.Equal(got, want) {
		t.Fatalf("changed paths = %v, want %v", got, want)
	}
}
