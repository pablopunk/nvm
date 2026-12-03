package jobs

// RunNow starts a job now, even while its backoff runs. It fails with ErrDisabled when the job is off or halted, and
// with ErrAlreadyRunning when the job is continuous and already running.
func (s *Scheduler) RunNow(id string) error {
	return s.start(id, ReasonManual, nil, true)
}

// SetEnabled turns a job on or off and saves the choice. Enabling a halted job clears the halt and its failure streak,
// so the next failure does not halt it again at once. Turning a job off stops its triggers; a run in progress finishes,
// except that of a continuous job, which is cancelled. Enabling a job that already runs changes nothing, so its
// triggers keep their deadlines. Turning an always-on job off fails with ErrAlwaysOn.
func (s *Scheduler) SetEnabled(id string, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return ErrClosed
	}
	r, ok := s.registeredLocked(id)
	if !ok {
		return ErrUnknownJob
	}
	if r.def.AlwaysOn && !enabled {
		return ErrAlwaysOn
	}
	if enabled && r.runnable() {
		return nil
	}
	r.userEnabled = &enabled
	if enabled && r.halted != "" {
		r.halted = ""
		forgetFailureStreakLocked(r)
	}
	s.installLocked(r)
	s.saveLocked(r)
	s.notifyLocked()
	return nil
}

// ClearError forgets the last failure, its streak and its backoff, so work waiting for the backoff starts now. A halted
// job stays halted until it is enabled.
func (s *Scheduler) ClearError(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.registeredLocked(id)
	if !ok {
		return ErrUnknownJob
	}
	r.lastOutcome, r.lastError = "", ""
	forgetFailureStreakLocked(r)
	s.dispatchLocked(r)
	s.notifyLocked()
	return nil
}
