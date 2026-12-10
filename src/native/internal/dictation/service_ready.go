package dictation

import "time"

// awaitReady waits until the capture has heard the microphone. A wait that times out gives way to the next microphone
// of the order, or opens the same one again when no other is left, under the retry policy; once the tries are spent the
// start fails with ErrNotReady. A capture that ends first fails the start with ErrNotReady, or with its own failure when
// that cannot pass. Any sound caught stays in the history.
func (s *Service) awaitReady(op *operation) error {
	timeout := s.cfg.ReadyTimeout
	if timeout == 0 {
		timeout = defaultReadyTimeout
	}
	onRetry := s.retryWarning("dictation.ready-retry")
	for attempt := 1; ; attempt++ {
		switch s.waitReady(op, timeout) {
		case readyHeard:
			s.mu.Lock()
			active := s.cur == op && op.captureCtx.Err() == nil
			s.mu.Unlock()
			if !active {
				return ErrCancelled
			}
			return nil
		case readyCaptureEnded:
			return s.abandonStart(op, true)
		}
		if attempt >= op.retry.attempts() {
			return s.abandonStart(op, false)
		}
		onRetry(attempt, ErrNotReady)
		if op.order.hasAlternative() {
			op.order.failCurrent()
		} else if op.retry.sleep(op.captureCtx, op.retry.wait(attempt)) != nil {
			return s.abandonStart(op, false)
		}
		op.restartStream()
	}
}

type readyOutcome int

const (
	readyHeard readyOutcome = iota
	readyCaptureEnded
	readyTimedOut
)

// waitReady waits one readiness timeout for the capture to hear the device.
func (s *Service) waitReady(op *operation, timeout time.Duration) readyOutcome {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-op.ready:
		return readyHeard
	case <-op.done:
		select {
		case <-op.ready:
			return readyHeard
		default:
			return readyCaptureEnded
		}
	case <-timer.C:
		return readyTimedOut
	}
}

// abandonStart ends a start that never became ready: the capture stops, the preparation is released, the service goes
// idle, and audio with sound is kept with the reason: ErrNotReady, or the capture's own failure when captureEnded and
// it failed for good, such as a refusal that came while it read. When a Cancel got there first, the start reports the
// cancellation instead, and the cancel keeps the audio.
func (s *Service) abandonStart(op *operation, captureEnded bool) error {
	s.mu.Lock()
	if s.cur != op {
		s.mu.Unlock()
		return ErrCancelled
	}
	s.cur = nil
	s.phase = PhaseIdle
	s.mu.Unlock()
	s.releasePreparation(op, false)
	cause := ErrNotReady
	if captureEnded && op.failure != nil && !transientFailure(op.failure) {
		cause = op.failure
	}
	return s.closeAbandoned(op, cause)
}
