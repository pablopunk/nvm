package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// PrepareTimeout is the safety cap on a tool's Prepare, above the longest budget a tool's own lookup keeps, such as the
// 5 s a screen window's resolve has. The question waits on Prepare, so a lookup that ignores its own budget fails the
// call with a tool error instead of leaving the turn answering with nothing to answer.
const PrepareTimeout = 10 * time.Second

// errPrepareTimedOut marks a Prepare that the safety cap ended.
var errPrepareTimedOut = errors.New("prepare timed out")

// prepareWithin runs tool's Prepare under a context that ends with the turn and at PrepareTimeout, so Stop or the cap
// cancels the lookup itself. A Prepare that reports the end of its context is reported as cancelled or timed out.
func (r *turnRun) prepareWithin(tool Tool, arguments json.RawMessage) (Prepared, error) {
	ctx, cancel := context.WithCancelCause(r.ctx)
	defer cancel(nil)
	stopCap := r.capPrepare(cancel)
	defer stopCap()
	prepared, err := tool.Prepare(ctx, arguments)
	if errors.Is(context.Cause(ctx), errPrepareTimedOut) {
		return Prepared{}, prepareTimedOut(tool)
	}
	return prepared, err
}

// capPrepare cancels a Prepare with errPrepareTimedOut once PrepareTimeout passes on the turn's clock. The returned stop
// ends the wait when Prepare returns first, so no goroutine outlives the call.
func (r *turnRun) capPrepare(cancel context.CancelCauseFunc) (stop func()) {
	done := make(chan struct{})
	expired := r.setup.Clock.After(PrepareTimeout)
	go func() {
		select {
		case <-expired:
			cancel(errPrepareTimedOut)
		case <-done:
		}
	}()
	return func() { close(done) }
}

// prepareTimedOut is the tool error of a Prepare that did not answer in time.
func prepareTimedOut(tool Tool) error {
	return fmt.Errorf("%s could not get ready within %s, so it did not run", tool.Name, PrepareTimeout)
}
