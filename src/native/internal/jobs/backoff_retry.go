package jobs

import (
	"strings"
	"time"
)

// A failed job waits out its backoff before triggers run it again. An event that arrives meanwhile is kept on the
// generation (generation.deferred) and runs once the backoff ends: from the retry timer, or, when a run succeeds
// first and clears the backoff, from the run queued behind it. Either way the kept events are the older ones, so
// events that arrived later stay later and keep their reason.

// deferPastBackoffLocked keeps an event run that arrives during the backoff, merged with any kept before, for when the
// backoff ends. Other runs only arm the retry. The caller holds s.mu.
func (s *Scheduler) deferPastBackoffLocked(r *record, reason string, payload Payload) {
	if gen := r.gen; gen != nil && strings.HasPrefix(reason, reasonEventPrefix) {
		var previous Payload
		if gen.deferred != nil {
			previous = gen.deferred.payload
		}
		gen.deferred = &queuedRun{reason: reason, payload: mergePayloads(previous, payload), gen: gen}
	}
	s.armRetryLocked(r)
}

// armRetryLocked starts one timer that runs the job when its backoff ends. Only one is armed per generation, and the
// retry belongs to that generation: once the triggers are replaced, disabled or halted, or the backoff ends early,
// it is cancelled.
func (s *Scheduler) armRetryLocked(r *record) {
	gen := r.gen
	if gen == nil || gen.retryArmed {
		return
	}
	gen.retryArmed = true
	stop := make(chan struct{})
	gen.retryStop = stop
	id := r.def.ID
	timer := s.once(r.backoffUntil.Sub(s.clock.Now()))
	s.notifyLocked()
	s.goGuarded("jobs.retry."+id, func() {
		fired := s.await(timer, stop)
		s.mu.Lock()
		defer s.mu.Unlock()
		r, current := s.currentLocked(id, gen)
		if !fired || !current || gen.retryStop != stop {
			return
		}
		gen.retryArmed, gen.retryStop = false, nil
		s.retryLocked(r, gen)
		s.notifyLocked()
	})
}

// cancelRetry stops the generation's retry timer, if one is armed.
func (gen *generation) cancelRetry() {
	if gen.retryStop != nil {
		close(gen.retryStop)
	}
	gen.retryArmed, gen.retryStop = false, nil
}

// retryLocked starts the run the backoff held back: the events kept during it, or a plain retry. When another run
// started meanwhile (a Run Now), the kept events join the run queued behind it as the older ones. The caller holds
// s.mu.
func (s *Scheduler) retryLocked(r *record, gen *generation) {
	deferred := gen.deferred
	gen.deferred = nil
	switch {
	case deferred == nil:
		_ = s.startLocked(r.def.ID, ReasonRetry, nil, false)
	case r.running:
		r.pending = olderFirst(deferred, currentPending(r), r.gen)
		s.notifyLocked()
	default:
		_ = s.startLocked(r.def.ID, deferred.reason, deferred.payload, false)
	}
}

// withKeptEventsLocked is the run to start after a run finished: queued, with the events kept during a backoff merged
// in first when that backoff is over (the run succeeded and cleared it). The retry timer is then cancelled, since
// nothing is left for it. The caller holds s.mu.
func (s *Scheduler) withKeptEventsLocked(r *record, queued *queuedRun, now time.Time) *queuedRun {
	gen := r.gen
	if gen == nil || gen.deferred == nil || now.Before(r.backoffUntil) {
		return queued
	}
	deferred := gen.deferred
	gen.deferred = nil
	gen.cancelRetry()
	if queued != nil && queued.gen != gen {
		queued = nil
	}
	return olderFirst(deferred, queued, gen)
}

// currentPending is the run queued behind the running one for the current generation, or nil.
func currentPending(r *record) *queuedRun {
	if r.pending == nil || r.pending.gen != r.gen {
		return nil
	}
	return r.pending
}

// olderFirst combines an older run with a newer one queued for gen: the older payload first, the newer reason (unless
// it is only a Run Now), and the newer run's manual flag.
func olderFirst(older, newer *queuedRun, gen *generation) *queuedRun {
	if newer == nil {
		return &queuedRun{reason: older.reason, payload: older.payload, gen: gen}
	}
	reason := newer.reason
	if reason == ReasonManual {
		reason = older.reason
	}
	return &queuedRun{reason: reason, payload: mergePayloads(older.payload, newer.payload), gen: gen, manual: newer.manual}
}
