package extai

import (
	"context"
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

func withCallDeadline(ctx context.Context, clock platform.Clock, timeout time.Duration, deadlineUnixMs int64) (context.Context, context.CancelFunc) {
	ctx, cancel := withDeadline(ctx, clock, timeout)
	if deadlineUnixMs == 0 {
		return ctx, cancel
	}
	ctx, cancelDeadline := context.WithDeadlineCause(ctx, time.UnixMilli(deadlineUnixMs), ErrTimedOut)
	return ctx, func() {
		cancelDeadline()
		cancel()
	}
}

// withDeadline returns ctx ending with ErrTimedOut once d has passed on clock. The returned cancel ends the context
// without a timeout and releases the timer; it is safe to call more than once.
func withDeadline(ctx context.Context, clock platform.Clock, d time.Duration) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(ctx)
	go func() {
		select {
		case <-clock.After(d):
			cancel(ErrTimedOut)
		case <-ctx.Done():
		}
	}()
	return ctx, func() { cancel(context.Canceled) }
}
