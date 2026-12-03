package toolservers

import (
	"errors"
	"fmt"
	"time"
)

// Restart policy after a failed start or a crash: wait 1 s, 4 s, then 16 s; after 3 failures within 10 minutes the
// server is Failed until the user tests or edits it.
var restartBackoffs = []time.Duration{time.Second, 4 * time.Second, 16 * time.Second}

const (
	failureWindow     = 10 * time.Minute
	failuresUntilStop = 3
)

// Restart refusals.
var (
	ErrServerFailed   = errors.New("the server failed repeatedly; test or edit it to try again")
	ErrRestartBackoff = errors.New("the server failed recently; it restarts shortly")
)

type restartRecord struct {
	failures []time.Time
	failed   bool
	next     time.Time
}

func (r *restartRecord) recordFailure(now time.Time) {
	kept := r.failures[:0]
	for _, at := range r.failures {
		if now.Sub(at) < failureWindow {
			kept = append(kept, at)
		}
	}
	r.failures = append(kept, now)
	if len(r.failures) >= failuresUntilStop {
		r.failed = true
		return
	}
	r.next = now.Add(restartBackoffs[len(r.failures)-1])
}

func (r *restartRecord) blocked(now time.Time) error {
	if r.failed {
		return ErrServerFailed
	}
	if now.Before(r.next) {
		return fmt.Errorf("%w (in %s)", ErrRestartBackoff, r.next.Sub(now).Round(time.Second))
	}
	return nil
}
