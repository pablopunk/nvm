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
	stop := make(chan struct{})
	r.stop = stop
	now := s.clock.Now()
	for _, trigger := range r.def.Triggers {
		switch trigger.Kind {
		case TriggerStartup:
			r.nextAt = now.Add(trigger.Delay)
			s.startAfter(r.def.ID, stop, trigger.Delay, ReasonStartup)
		case TriggerInterval:
			s.intervalTrigger(r, trigger, stop, now)
		}
	}
}

// stopLocked cancels the job's triggers and pending events. A run in progress is not touched. The caller holds s.mu.
func (s *Scheduler) stopLocked(r *record) {
	if r.stop != nil {
		close(r.stop)
		r.stop = nil
	}
	for index, pending := range r.events {
		close(pending.stop)
		delete(r.events, index)
	}
	r.nextAt = time.Time{}
}

// intervalTrigger starts the interval loop and, when the last finished run is overdue under the missed policy,
// one catch-up run.
func (s *Scheduler) intervalTrigger(r *record, trigger Trigger, stop <-chan struct{}, now time.Time) {
	id := r.def.ID
	first := firstInterval(trigger)
	r.nextAt = now.Add(first)
	if missedDue(trigger, r.lastFinished, now) {
		s.startAfter(id, stop, trigger.Delay, ReasonMissed)
	}
	firstTick := s.clock.NewTicker(first)
	s.goGuarded("jobs.interval."+id, func() {
		s.intervalLoop(id, trigger, firstTick, stop)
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
func (s *Scheduler) intervalLoop(id string, trigger Trigger, firstTick platform.Ticker, stop <-chan struct{}) {
	if !s.await(firstTick, stop) {
		return
	}
	s.tick(id, trigger.Every, stop)
	periodic := s.clock.NewTicker(trigger.Every)
	defer periodic.Stop()
	for {
		select {
		case <-stop:
			return
		case <-s.ctx.Done():
			return
		case <-periodic.C():
			s.tick(id, trigger.Every, stop)
		}
	}
}

// tick asks for an interval run and moves the next-run time one period ahead, under one lock, so a view that sees the
// new time knows this tick was handled. stop is the generation of the triggers that fired: a tick of triggers that a
// re-registration, a disable or a halt replaced does nothing, and a job the run left not runnable gets no next time.
func (s *Scheduler) tick(id string, every time.Duration, stop <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.jobs[id]
	if !ok || !isInstalledGeneration(r, stop) {
		return
	}
	_ = s.startLocked(id, ReasonInterval, nil, false)
	if r.runnable() && isInstalledGeneration(r, stop) {
		r.nextAt = s.clock.Now().Add(every)
		s.notifyLocked()
	}
}

// isInstalledGeneration reports whether stop belongs to the triggers the job runs now. Each install makes a new stop
// channel, so it identifies one generation of triggers. The caller holds s.mu.
func isInstalledGeneration(r *record, stop <-chan struct{}) bool {
	return r.stop != nil && (<-chan struct{})(r.stop) == stop
}

// startAfter runs the job once for reason after delay, unless stop closes first.
func (s *Scheduler) startAfter(id string, stop <-chan struct{}, delay time.Duration, reason string) {
	timer := s.once(delay)
	s.goGuarded("jobs.once."+id, func() {
		if s.await(timer, stop) {
			_ = s.start(id, reason, nil, false)
		}
	})
}
