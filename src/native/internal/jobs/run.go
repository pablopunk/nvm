package jobs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pablopunk/nvm/native/internal/logx"
	"github.com/pablopunk/nvm/native/internal/safego"
)

// Reasons a run starts for, as the run's Reason and the history show them.
const (
	ReasonManual     = "manual"
	ReasonStartup    = "startup"
	ReasonInterval   = "interval"
	ReasonMissed     = "missed"
	ReasonRetry      = "retry"
	reasonOverBudget = "over the run budget"
)

// start runs the job now, or queues it behind the run in progress, or defers it past a backoff, or skips it when the
// budget is spent. Manual runs ignore backoff. Interval runs that find the job busy are dropped, not queued.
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
	now := s.clock.Now()
	switch {
	case r.running && manual && r.def.Continuous && !r.retiring():
		return ErrAlreadyRunning
	case r.running:
		s.queueLocked(r, reason, payload, manual)
		return nil
	case !manual && now.Before(r.backoffUntil):
		s.deferPastBackoffLocked(r, reason, payload)
		return nil
	case s.overBudgetLocked(r, now):
		s.recordLocked(r, HistoryEntry{StartedAt: now, FinishedAt: now, Outcome: OutcomeSkipped, Reason: reason, Error: reasonOverBudget})
		s.notifyLocked()
		return nil
	}
	s.beginLocked(r, reason, payload, now)
	return nil
}

// queueLocked keeps the latest reason of a run that waits for the running one and merges the payloads of the events
// that arrive meanwhile. An interval tick is dropped while a run of the current generation is active, since that run
// does the period's work; behind a retiring run it is queued like any other trigger. A queued Run Now stays manual,
// so it skips the backoff, but an event merged with it gives the run its reason, so the run says which event it
// carries; the reason is manual only when no event was merged.
func (s *Scheduler) queueLocked(r *record, reason string, payload Payload, manual bool) {
	if reason == ReasonInterval && !r.retiring() {
		return
	}
	var previous Payload
	if r.pending != nil && r.pending.gen == r.gen {
		previous = r.pending.payload
		manual = manual || r.pending.manual
		if reason == ReasonManual {
			reason = r.pending.reason
		}
	}
	r.pending = &queuedRun{reason: reason, payload: mergePayloads(previous, payload), gen: r.gen, manual: manual}
	s.notifyLocked()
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
	queued := r.pending
	r.pending = nil
	halted := !r.runnable()
	if halted {
		s.stopLocked(r)
	} else if r.def.Continuous && entry.Outcome == OutcomeFailed {
		s.armRetryLocked(r)
	}
	if queued != nil && !halted {
		s.startQueuedLocked(r, queued)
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

// overBudgetLocked reports whether the job already started its budgeted number of runs in the window.
func (s *Scheduler) overBudgetLocked(r *record, now time.Time) bool {
	budget := r.def.Budget
	if budget.MaxRuns <= 0 {
		return false
	}
	r.startTimes = prune(r.startTimes, now, budget.Window)
	return len(r.startTimes) >= budget.MaxRuns
}

// retryLocked starts the run the backoff held back: the events kept during it, or a plain retry. When another run
// started meanwhile (a Run Now), the kept events join the run queued behind it as the older ones, so events that
// arrived later stay later and keep their reason. The caller holds s.mu.
func (s *Scheduler) retryLocked(r *record, gen *generation) {
	deferred := gen.deferred
	gen.deferred = nil
	switch {
	case deferred == nil:
		_ = s.startLocked(r.def.ID, ReasonRetry, nil, false)
	case r.running:
		s.queueBeforeNewerLocked(r, deferred)
	default:
		_ = s.startLocked(r.def.ID, deferred.reason, deferred.payload, false)
	}
}

// queueBeforeNewerLocked queues an older run behind the running one, merging it under the run already queued so that
// run's events come last and its event reason wins. The caller holds s.mu.
func (s *Scheduler) queueBeforeNewerLocked(r *record, older *queuedRun) {
	newer := r.pending
	if newer == nil || newer.gen != r.gen {
		r.pending = &queuedRun{reason: older.reason, payload: older.payload, gen: r.gen}
		s.notifyLocked()
		return
	}
	reason := newer.reason
	if reason == ReasonManual {
		reason = older.reason
	}
	r.pending = &queuedRun{reason: reason, payload: mergePayloads(older.payload, newer.payload), gen: r.gen, manual: newer.manual}
	s.notifyLocked()
}

// deferPastBackoffLocked keeps an event run that arrives during the backoff, merged with any kept before, for the
// retry to start when the backoff ends. Other runs only arm the retry. The caller holds s.mu.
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
// retry belongs to that generation: once the triggers are replaced, disabled or halted, it does nothing.
func (s *Scheduler) armRetryLocked(r *record) {
	gen := r.gen
	if gen == nil || gen.retryArmed {
		return
	}
	gen.retryArmed = true
	id := r.def.ID
	timer := s.once(r.backoffUntil.Sub(s.clock.Now()))
	s.notifyLocked()
	s.goGuarded("jobs.retry."+id, func() {
		fired := s.await(timer, gen.done)
		s.mu.Lock()
		defer s.mu.Unlock()
		r, current := s.currentLocked(id, gen)
		if !current {
			return
		}
		gen.retryArmed = false
		if fired {
			s.retryLocked(r, gen)
		}
		s.notifyLocked()
	})
}
