package jobs

// generation is one installed set of a job's triggers. Each install makes a new one and stopLocked ends it. Every
// timer the set starts (startup, missed run, interval tick, debounced event, retry after a backoff) holds its
// generation and acts, under the lock, only while that generation is still the job's current one, so a callback of
// replaced, disabled or halted triggers does nothing and never touches the state of the triggers that replaced it.
type generation struct {
	done chan struct{}
	// retryArmed is set while a retry timer of this generation waits for the backoff to end.
	retryArmed bool
}

func newGeneration() *generation {
	return &generation{done: make(chan struct{})}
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
