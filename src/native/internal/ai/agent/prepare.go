package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/pablopunk/nvm/native/internal/safego"
)

// PrepareTimeout bounds a tool's Prepare. The question waits on it, so a lookup that stops answering fails the call
// with a tool error instead of leaving the turn answering with nothing to answer.
const PrepareTimeout = 3 * time.Second

// errPrepareFailed is how a Prepare that panicked ends.
var errPrepareFailed = errors.New("the tool failed unexpectedly")

// preparedCall is how one Prepare ended.
type preparedCall struct {
	prepared Prepared
	err      error
}

// prepareWithin runs tool's Prepare off the turn's goroutine and waits for it until PrepareTimeout passes or the turn
// ends. A Prepare that outlives the wait is left to finish on its own and its answer is dropped.
func (r *turnRun) prepareWithin(tool Tool, arguments json.RawMessage) (Prepared, error) {
	done := make(chan preparedCall, 1)
	safego.Go("agent.prepare."+tool.Name, func(context.Context) {
		call := preparedCall{err: errPrepareFailed}
		defer func() { done <- call }()
		call.prepared, call.err = tool.Prepare(arguments)
	})
	select {
	case call := <-done:
		return call.prepared, call.err
	case <-r.ctx.Done():
		return Prepared{}, r.ctx.Err()
	case <-r.setup.Clock.After(PrepareTimeout):
		return Prepared{}, prepareTimedOut(tool)
	}
}

// prepareTimedOut is the tool error of a Prepare that did not answer in time.
func prepareTimedOut(tool Tool) error {
	return fmt.Errorf("%s could not get ready within %s, so it did not run", tool.Name, PrepareTimeout)
}
