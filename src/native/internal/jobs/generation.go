package jobs

import "errors"

// generation is one installed set of a job's triggers. Each install makes a new one and stopLocked ends it. Every
// timer the set starts (startup, missed run, interval tick, debounced event, retry after a backoff) holds its
// generation and acts, under the lock, only while that generation is still the job's current one, so a callback of
// replaced, disabled or halted triggers does nothing and never touches the state of the triggers that replaced it.
type generation struct {
	done chan struct{}
	// retryArmed is set while a retry timer of this generation waits for the backoff to end.
	retryArmed bool
	// retryStop cancels the armed retry timer.
	retryStop chan struct{}
	// deferred is the event run that arrived during the backoff, with its merged payload. The retry starts it, so the
	// event is not lost; replacing the generation drops it with the triggers that asked for it.
	deferred *queuedRun
}

func newGeneration() *generation {
	return &generation{done: make(chan struct{})}
}

// registeredLocked returns the record of a registered job: not one that was removed while its run still returns. The
// caller holds s.mu.
func (s *Scheduler) registeredLocked(id string) (*record, bool) {
	r, ok := s.jobs[id]
	if !ok || r.removed {
		return nil, false
	}
	return r, true
}

// currentLocked returns the job's record when gen is still its installed generation. The caller holds s.mu.
func (s *Scheduler) currentLocked(id string, gen *generation) (*record, bool) {
	r, ok := s.jobs[id]
	if !ok || gen == nil || r.gen != gen {
		return nil, false
	}
	return r, true
}

// startForGeneration starts the job for reason when gen is still its installed generation.
func (s *Scheduler) startForGeneration(id string, gen *generation, reason string, payload Payload) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, current := s.currentLocked(id, gen); current {
		_ = s.startLocked(id, reason, payload, false)
	}
}

// retiring reports whether the run in progress started under a generation that is no longer installed. The caller
// holds s.mu.
func (r *record) retiring() bool {
	return r.running && r.runGen != r.gen
}

// retireLocked releases the job when a retiring run returns. The run happened, so the history logs it with its real
// result; but its outcome belongs to triggers that no longer exist, so it counts toward no run or failure total,
// streak, halt or next run. The run the current generation queued meanwhile then starts. The caller holds s.mu.
func (s *Scheduler) retireLocked(r *record, run Run, err error) {
	now := s.clock.Now()
	outcome, reason := outcomeOf(err)
	s.recordLocked(r, HistoryEntry{StartedAt: run.StartedAt, FinishedAt: now, Duration: now.Sub(run.StartedAt), Reason: run.Reason, Outcome: outcome, Error: reason, Retired: true})
	r.running = false
	r.runGen = nil
	r.restoreLastRun()
	endContinuousRunLocked(r)
	if r.removed {
		delete(s.jobs, r.def.ID)
		s.notifyLocked()
		return
	}
	queued := r.pending
	r.pending = nil
	if queued != nil {
		s.startQueuedLocked(r, queued)
	}
	s.notifyLocked()
}

// startQueuedLocked starts a queued run while the generation that queued it is still installed. The caller holds s.mu.
func (s *Scheduler) startQueuedLocked(r *record, queued *queuedRun) {
	if queued.gen != nil && queued.gen == r.gen {
		_ = s.startLocked(r.def.ID, queued.reason, queued.payload, queued.manual)
	}
}

// outcomeOf is how a run that returned err ended, and the text the history keeps for it.
func outcomeOf(err error) (Outcome, string) {
	var skipped Skipped
	switch {
	case errors.As(err, &skipped):
		return OutcomeSkipped, skipped.Reason
	case err != nil:
		return OutcomeFailed, err.Error()
	}
	return OutcomeSucceeded, ""
}
