package extjobs

import (
	"context"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/effects"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
	"github.com/pablopunk/nvm/native/internal/jobs"
)

// presenceHost records the presence a job's run reaches the extension host with.
type presenceHost struct {
	*fakeHost
	seen chan effects.Presence
}

func (h presenceHost) RunCommandFor(ctx context.Context, _ manager.CommandTarget, _ api.Invocation) (api.Result, *api.Failure, error) {
	h.seen <- effects.PresenceOf(protocol.WithRequestMethod(ctx, protocol.MethodRun))
	return api.Result{}, nil, nil
}

// TestAJobRunsInTheBackgroundEvenWhenTheUserAskedForIt: a Run now from a palette action, a search or another job is
// still a job, so an effect that asks the user is refused in it.
func TestAJobRunsInTheBackgroundEvenWhenTheUserAskedForIt(t *testing.T) {
	host := presenceHost{fakeHost: &fakeHost{}, seen: make(chan effects.Presence, 1)}
	adapter := New(context.Background(), Config{Host: func() Host { return host }})
	defer adapter.Close()
	run := adapter.runCommand(plan{extensionID: "acme.test", command: api.Command{ID: "sync", Title: "Sync"}})
	if err := run(effects.WithUserPresence(context.Background()), jobs.Run{Reason: jobs.ReasonManual}); err != nil {
		t.Fatal(err)
	}
	if got := <-host.seen; got != effects.PresenceBackground {
		t.Fatalf("a job's run reached the host as %v; want background", got)
	}
}
