package jobs

import (
	"time"

	"github.com/pablopunk/nvm/native/internal/platform"
)

// installLocked stops the job's current triggers and starts the ones its definition declares, when it is runnable.
// Timers are created here, under the lock, so their deadlines are fixed when the job is installed. The caller holds
// s.mu.
func (s *Scheduler) installLocked(r *record) {
	s.stopLocked(r)
	if !r.runnable() {
		return
	}
	gen := newGeneration()
	r.gen = gen
	now := s.clock.Now()
	for _, trigger := range r.def.Triggers {
		switch trigger.Kind {
		case TriggerStartup:
			r.nextAt = now.Add(trigger.Delay)
			s.startAfter(r.def.ID, gen, trigger.Delay, ReasonStartup, nil)
		case TriggerInterval:
			s.intervalTrigger(r, trigger, gen, now)
		case TriggerSchedule:
			s.scheduleTrigger(r, trigger, gen, now)
		}
	}
}

// stopLocked ends the job's generation: its triggers, its pending events, the run queued behind the running one and
// the run of a continuous job, which is cancelled. Any other run in progress goes on and retires when it returns. The
// caller holds s.mu.
func (s *Scheduler) stopLocked(r *record) {
	s.cancelAttemptLocked(r)
	if r.gen != nil {
		close(r.gen.done)
		r.gen = nil
	}
	r.pending = nil
	endContinuousRunLocked(r)
	for index, pending := range r.events {
		close(pending.stop)
		delete(r.events, index)
	}
	r.nextAt = time.Time{}
}

// intervalTrigger starts the interval loop and, when the last finished run is overdue under the missed policy,
// one catch-up run.
func (s *Scheduler) intervalTrigger(r *record, trigger Trigger, gen *generation, now time.Time) {
	id := r.def.ID
	first := firstInterval(trigger)
	r.nextAt = now.Add(first)
	if missedDue(trigger, r.lastFinished, now) {
		s.startAfter(id, gen, trigger.Delay, ReasonMissed, Payload{MissedTrigger: TriggerInterval})
	}
	firstTick := s.clock.NewTicker(first)
	s.goGuarded("jobs.interval."+id, func() {
		s.intervalLoop(id, trigger, firstTick, gen)
	})
}

// firstInterval is how long an interval job waits before its first run: its delay, or one period.
func firstInterval(trigger Trigger) time.Duration {
	if trigger.Delay > 0 {
		return trigger.Delay
	}
	return trigger.Every
}

// intervalLoop runs the job after the first wait and then every period until stop closes. A run that falls due while
// a previous one still runs is dropped by start, so a period never overlaps itself.
func (s *Scheduler) intervalLoop(id string, trigger Trigger, firstTick platform.Ticker, gen *generation) {
	if !s.await(firstTick, gen.done) {
		return
	}
	s.tick(id, trigger.Every, gen)
	periodic := s.clock.NewTicker(trigger.Every)
	defer periodic.Stop()
	for {
		select {
		case <-gen.done:
			return
		case <-s.ctx.Done():
			return
		case <-periodic.C():
			s.tick(id, trigger.Every, gen)
		}
	}
}

// tick asks for an interval run and moves the next-run time one period ahead, under one lock, so a view that sees the
// new time knows this tick was handled. gen is the generation of the triggers that fired: a tick of triggers that a
// re-registration, a disable or a halt replaced does nothing, and a job the run left not runnable gets no next time.
func (s *Scheduler) tick(id string, every time.Duration, gen *generation) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.currentLocked(id, gen)
	if !ok {
		return
	}
	_ = s.startLocked(id, ReasonInterval, nil, false)
	if _, current := s.currentLocked(id, gen); current && r.runnable() {
		r.nextAt = s.clock.Now().Add(every)
		s.notifyLocked()
	}
}

// startAfter runs the job once for reason after delay, while gen is still its installed generation.
func (s *Scheduler) startAfter(id string, gen *generation, delay time.Duration, reason string, payload Payload) {
	timer := s.once(delay)
	s.goGuarded("jobs.once."+id, func() {
		if s.await(timer, gen.done) {
			s.startForGeneration(id, gen, reason, payload)
		}
	})
}
