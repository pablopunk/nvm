package jobs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// Reasons a run starts for, as the run's Reason and the history show them.
const (
	ReasonManual   = "manual"
	ReasonStartup  = "startup"
	ReasonInterval = "interval"
	ReasonSchedule = "schedule"
	ReasonMissed   = "missed"
	ReasonRetry    = "retry"
)

// start asks for a run of the job: it joins the job's pending run, which starts when no run is in progress, no
// backoff holds it (a manual run ignores the backoff) and the run budget has room. See pending_work.go.
func (s *Scheduler) start(id, reason string, payload Payload, manual bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.startLocked(id, reason, payload, manual)
}

// startLocked is start for a caller that holds s.mu.
func (s *Scheduler) startLocked(id, reason string, payload Payload, manual bool) error {
	if s.closed {
		return ErrClosed
	}
	r, ok := s.registeredLocked(id)
	if !ok {
		return ErrUnknownJob
	}
	if !r.runnable() {
		if manual {
			return ErrDisabled
		}
		return nil
	}
	if r.running && manual && r.def.Continuous && !r.retiring() {
		return ErrAlreadyRunning
	}
	s.requestLocked(r, reason, payload, manual)
	return nil
}

// beginLocked marks the job running and hands its function to a goroutine.
func (s *Scheduler) beginLocked(r *record, reason string, payload Payload, now time.Time) {
	r.running = true
	r.runGen = r.gen
	gen := r.gen
	r.lastReason = reason
	r.lastStarted = now
	r.startTimes = append(prune(r.startTimes, now, r.def.Budget.Window), now)
	run := Run{ID: r.def.ID, Reason: reason, Payload: payload, StartedAt: now}
	def := r.def
	ctx := s.ctx
	if def.Continuous {
		ctx, r.cancelRun = context.WithCancel(s.ctx)
	}
	s.goGuarded("jobs.run."+def.ID, func() {
		s.execute(ctx, gen, def, run)
	})
	s.notifyLocked()
}

// execute calls the job's function under safego with its budget and reports the outcome to finish.
func (s *Scheduler) execute(ctx context.Context, gen *generation, def Definition, run Run) {
	finishObservation := func(RunOutcome) {}
	if s.runObserver != nil {
		observedCtx, done := s.runObserver.BeginRun(ctx)
		if observedCtx != nil {
			ctx = observedCtx
		}
		if done != nil {
			finishObservation = done
		}
	}
	var unreported error
	err := safego.Run("jobs."+def.ID, func(ctx context.Context) error {
		err := def.Run(ctx, run)
		if isUnreportedOutcome(err) {
			unreported = err
			return nil
		}
		return err
	}, s.safegoOptions(safego.WithContext(ctx), safego.WithClock(s.clock), safego.WithTimeout(runTimeout(def)))...)
	if err == nil && unreported != nil {
		err = unreported
	}
	finishObservation(observedOutcome(err))
	s.finish(def.ID, gen, run, err)
}

// runTimeout is the definition's budget, or none for a continuous job, whose run lasts until it is stopped.
func runTimeout(def Definition) time.Duration {
	if def.Continuous {
		return 0
	}
	return def.Budget.timeout()
}

// isUnreportedOutcome reports whether a run's error is a skip or an expected failure, which the history records but the
// failure reporter never hears about.
func isUnreportedOutcome(err error) bool {
	var skipped Skipped
	var expected ExpectedFailure
	return errors.As(err, &skipped) || errors.As(err, &expected)
}

func observedOutcome(err error) RunOutcome {
	var skipped Skipped
	if errors.As(err, &skipped) {
		return RunSkipped
	}
	if err == nil {
		return RunSucceeded
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return RunTimedOut
	}
	if errors.Is(err, context.Canceled) {
		return RunCancelled
	}
	return RunFailed
}

// finish records the outcome of a run of the current generation, halts the job when its policy says so, and starts
// the run queued behind it. A retiring run only releases the job; a run of a removed job does nothing.
func (s *Scheduler) finish(id string, gen *generation, run Run, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.jobs[id]
	if !ok || !r.running || r.runGen != gen || s.savesCut {
		return
	}
	if r.retiring() {
		s.retireLocked(r, run, err)
		return
	}
	r.runGen = nil
	now := s.clock.Now()
	entry := HistoryEntry{StartedAt: run.StartedAt, FinishedAt: now, Duration: now.Sub(run.StartedAt), Reason: run.Reason, Outcome: OutcomeSucceeded}
	r.running = false
	endContinuousRunLocked(r)
	var skipped Skipped
	if errors.As(err, &skipped) {
		entry.Outcome, entry.Error = OutcomeSkipped, skipped.Reason
		if count := len(r.startTimes); count > 0 && r.startTimes[count-1].Equal(run.StartedAt) {
			r.startTimes = r.startTimes[:count-1]
		}
	} else if err != nil {
		entry.Outcome, entry.Error = OutcomeFailed, err.Error()
		if r.def.Continuous && entry.Duration >= ContinuousHealthyRun {
			forgetFailureStreakLocked(r)
		}
		s.noteFailureLocked(r, now, err)
	} else {
		noteSuccessLocked(r)
	}
	if entry.Outcome != OutcomeSkipped {
		r.lastFinished, r.lastDuration = now, entry.Duration
	}
	s.recordLocked(r, entry)
	if entry.Outcome == OutcomeSkipped {
		r.restoreLastRun()
	}
	switch {
	case !r.runnable():
		s.stopLocked(r)
	case r.def.Continuous && entry.Outcome == OutcomeFailed:
		s.requestLocked(r, ReasonRetry, nil, false)
	default:
		s.dispatchLocked(r)
	}
	s.notifyLocked()
}

// endContinuousRunLocked cancels the context of a continuous job's run in progress, if any. The caller holds s.mu.
func endContinuousRunLocked(r *record) {
	if r.cancelRun != nil {
		r.cancelRun()
		r.cancelRun = nil
	}
}

// noteFailureLocked counts a failed run, starts its backoff and halts the job when the failures in the halt window
// reach the limit. An always-on job is never halted.
func (s *Scheduler) noteFailureLocked(r *record, now time.Time, err error) {
	failures, within := r.def.Halt.limits()
	r.failures++
	r.consecutive++
	r.lastOutcome, r.lastError = OutcomeFailed, err.Error()
	r.backoffUntil = now.Add(r.def.Backoff.delayAfter(r.consecutive))
	r.failureTimes = append(prune(r.failureTimes, now, within), now)
	if len(r.failureTimes) < failures || r.def.AlwaysOn {
		return
	}
	r.halted = fmt.Sprintf("Stopped after %d failures within %s. Last error: %s", len(r.failureTimes), within, err)
	s.log.Warn("jobs.halted", logx.F{"job": r.def.ID, "failures": len(r.failureTimes)})
}

// forgetFailureStreakLocked starts the job's failure count afresh: no streak, no backoff, an empty halt window.
func forgetFailureStreakLocked(r *record) {
	r.consecutive = 0
	r.backoffUntil = time.Time{}
	r.failureTimes = nil
}

// noteSuccessLocked counts a successful run and clears the failure streak.
func noteSuccessLocked(r *record) {
	r.runs++
	r.consecutive = 0
	r.backoffUntil = time.Time{}
	r.lastOutcome, r.lastError = OutcomeSucceeded, ""
}

// recordLocked puts an entry at the top of the job's history and saves the job.
func (s *Scheduler) recordLocked(r *record, entry HistoryEntry) {
	history := append([]HistoryEntry{entry}, r.history...)
	r.history = history[:min(len(history), maxHistory)]
	s.saveLocked(r)
}
