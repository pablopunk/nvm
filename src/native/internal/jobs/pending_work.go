package jobs

import (
	"strings"
	"time"
)

// Each job holds at most one pending run: the work its triggers and Run Now asked for that has not started. Every
// request merges into it (payloads in arrival order, the latest meaningful reason, manual when any request was), and
// only a dispatch takes it, or replacing, disabling or halting the triggers drops it. The gates decide only when it
// starts: a run in progress holds it until the run returns; a backoff (unless it is manual) and a spent run budget hold
// it until the one next-attempt timer fires at the later of the two. A success clears the backoff and dispatches at
// once, budget permitting.

// requestLocked merges a run request into the job's pending run and dispatches it when nothing holds it. An interval
// tick is dropped while a run of the current generation is active, since that run does the period's work. The caller
// holds s.mu.
func (s *Scheduler) requestLocked(r *record, reason string, payload Payload, manual bool) {
	if reason == ReasonInterval && r.running && !r.retiring() {
		return
	}
	pending := currentPending(r)
	if pending == nil {
		r.pending = &queuedRun{reason: reason, payload: payload, gen: r.gen, manual: manual}
	} else {
		r.pending = &queuedRun{
			reason:  laterReason(pending.reason, reason),
			payload: mergePayloads(pending.payload, payload),
			gen:     r.gen,
			manual:  pending.manual || manual,
		}
	}
	s.dispatchLocked(r)
	s.notifyLocked()
}

// dispatchLocked starts the pending run when no gate holds it, or arms the next-attempt timer for when the gates open.
// A pending run of replaced triggers is dropped. The caller holds s.mu.
func (s *Scheduler) dispatchLocked(r *record) {
	if r.pending != nil && r.pending.gen != r.gen {
		r.pending = nil
	}
	pending := r.pending
	if pending == nil || !r.runnable() {
		s.cancelAttemptLocked(r)
		return
	}
	if r.running {
		return
	}
	now := s.clock.Now()
	if at := s.earliestStartLocked(r, pending.manual, now); at.After(now) {
		s.armAttemptLocked(r, at)
		return
	}
	r.pending = nil
	s.cancelAttemptLocked(r)
	s.beginLocked(r, pending.reason, pending.payload, now)
}

// earliestStartLocked is when the gates let the pending run start: after the backoff (which a manual run ignores) and
// once the run budget has room. The caller holds s.mu.
func (s *Scheduler) earliestStartLocked(r *record, manual bool, now time.Time) time.Time {
	at := now
	if !manual && now.Before(r.backoffUntil) {
		at = r.backoffUntil
	}
	if free := s.budgetFreeAtLocked(r, now); free.After(at) {
		at = free
	}
	return at
}

// budgetFreeAtLocked is when the run budget next has room, or the zero time when it has room now. The caller holds
// s.mu.
func (s *Scheduler) budgetFreeAtLocked(r *record, now time.Time) time.Time {
	budget := r.def.Budget
	if budget.MaxRuns <= 0 {
		return time.Time{}
	}
	r.startTimes = prune(r.startTimes, now, budget.Window)
	if len(r.startTimes) < budget.MaxRuns {
		return time.Time{}
	}
	return r.startTimes[len(r.startTimes)-budget.MaxRuns].Add(budget.Window)
}

// armAttemptLocked sets the job's one next-attempt timer to at, replacing any other. When it fires for the current
// generation, the pending run is dispatched again. The caller holds s.mu.
func (s *Scheduler) armAttemptLocked(r *record, at time.Time) {
	if r.attemptStop != nil && r.attemptAt.Equal(at) {
		return
	}
	s.cancelAttemptLocked(r)
	stop := make(chan struct{})
	r.attemptStop, r.attemptAt = stop, at
	id, gen := r.def.ID, r.gen
	timer := s.once(at.Sub(s.clock.Now()))
	s.goGuarded("jobs.attempt."+id, func() {
		if !s.await(timer, stop) {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		r, current := s.currentLocked(id, gen)
		if !current || r.attemptStop != stop {
			return
		}
		r.attemptStop, r.attemptAt = nil, time.Time{}
		s.dispatchLocked(r)
		s.notifyLocked()
	})
}

// cancelAttemptLocked stops the next-attempt timer, if one is armed. The caller holds s.mu.
func (s *Scheduler) cancelAttemptLocked(r *record) {
	if r.attemptStop != nil {
		close(r.attemptStop)
	}
	r.attemptStop, r.attemptAt = nil, time.Time{}
}

// currentPending is the job's pending run for its current generation, or nil.
func currentPending(r *record) *queuedRun {
	if r.pending == nil || r.pending.gen != r.gen {
		return nil
	}
	return r.pending
}

// laterReason is the reason a merged run carries: the newer request's, except that a Run Now never hides a trigger's
// reason, and a timer (interval, startup, retry) never hides an event's, so the run still says which event it carries.
func laterReason(older, newer string) string {
	switch {
	case newer == ReasonManual:
		return older
	case strings.HasPrefix(older, reasonEventPrefix) && !strings.HasPrefix(newer, reasonEventPrefix):
		return older
	}
	return newer
}
