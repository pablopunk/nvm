package supervisor

import (
	"context"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// The caller's deadline passes after the request was admitted to the child but before the extension accepted the
// arguments. The caller's error is not the outcome: the request lifecycle still reports the acceptance, once, so the
// command line answers started or unconfirmed, never that nothing ran.
func TestAnAdmittedRunOutlivesItsCallersDeadlineAndStillReportsAcceptance(t *testing.T) {
	r := newRuntime(t, "acme.slowlist", nil)
	defer r.Stop()
	startAndWait(t, r)
	heard := make(chan protocol.ArgumentsOutcome, 2)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	ctx = protocol.WithArgumentsOutcome(ctx, func(outcome protocol.ArgumentsOutcome) { heard <- outcome })
	invocation := &api.Invocation{Ref: api.ActionRef{ID: "greet"}, Launch: api.LaunchContext{Arguments: map[string]string{"name": "Ada"}}}
	if _, err := r.Call(ctx, protocol.MethodRun, "", invocation); err == nil {
		t.Fatal("the caller should have given up before the extension answered")
	}
	select {
	case outcome := <-heard:
		if !outcome.Accepted {
			t.Fatalf("an admitted run reported %+v after its caller's deadline", outcome)
		}
	case <-time.After(waitTimeout):
		t.Fatal("the admitted run never reported its outcome")
	}
	select {
	case extra := <-heard:
		t.Fatalf("a second outcome was reported: %+v", extra)
	case <-time.After(200 * time.Millisecond):
	}
}

// A request given up before it was admitted reports that it ended, which is certain to have run nothing.
func TestARunGivenUpBeforeAdmissionReportsThatItEnded(t *testing.T) {
	r := newRuntime(t, "acme.slowlist", nil)
	defer r.Stop()
	startAndWait(t, r)
	heard := make(chan protocol.ArgumentsOutcome, 1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ctx = protocol.WithArgumentsOutcome(ctx, func(outcome protocol.ArgumentsOutcome) { heard <- outcome })
	invocation := &api.Invocation{Ref: api.ActionRef{ID: "greet"}, Launch: api.LaunchContext{Arguments: map[string]string{"name": "Ada"}}}
	_, _ = r.Call(ctx, protocol.MethodRun, "", invocation)
	if outcome := <-heard; outcome.Accepted || outcome.Failure == nil {
		t.Fatalf("outcome %+v", outcome)
	}
}

// A command with an initial view runs on the palette page's context, which dismissing the palette cancels. Once its
// run with arguments was admitted, the dismissal ends only the palette's wait: the run goes on and reports its
// acceptance.
func TestDismissingThePaletteAfterDispatchDoesNotEndAnAdmittedArgumentRun(t *testing.T) {
	r := newRuntime(t, "acme.slowlist", nil)
	defer r.Stop()
	startAndWait(t, r)
	heard := make(chan protocol.ArgumentsOutcome, 2)
	ctx, dismiss := context.WithCancel(context.Background())
	ctx = protocol.WithArgumentsOutcome(ctx, func(outcome protocol.ArgumentsOutcome) { heard <- outcome })
	invocation := &api.Invocation{Ref: api.ActionRef{ID: "greet"}, AwaitInitialView: true,
		Launch: api.LaunchContext{Arguments: map[string]string{"name": "Ada"}}}
	go func() {
		time.Sleep(300 * time.Millisecond)
		dismiss()
	}()
	if _, err := r.Call(ctx, protocol.MethodRun, "", invocation); err == nil {
		t.Fatal("the dismissed palette should have stopped waiting before the extension answered")
	}
	select {
	case outcome := <-heard:
		if !outcome.Accepted {
			t.Fatalf("dismissal after dispatch ended the run: %+v", outcome)
		}
	case <-time.After(waitTimeout):
		t.Fatal("the admitted run never reported its outcome")
	}
}
