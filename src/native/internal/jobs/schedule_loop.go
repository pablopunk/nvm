package jobs

import (
	"time"
)

// scheduleTrigger starts the loop of a schedule trigger and, when its last due time passed unserved, one catch-up run.
func (s *Scheduler) scheduleTrigger(r *record, trigger Trigger, gen *generation, now time.Time) {
	id := r.def.ID
	s.noteNextAt(r, trigger.nextAfter(now))
	if missedSchedule(trigger, r.lastFinished, now) {
		s.startAfter(id, gen, trigger.Delay, ReasonMissed, Payload{MissedTrigger: TriggerSchedule})
	}
	s.goGuarded("jobs.schedule."+id, func() {
		s.scheduleLoop(id, trigger, gen)
	})
}

// noteNextAt records the earliest next run among the job's triggers. The caller holds s.mu.
func (s *Scheduler) noteNextAt(r *record, at time.Time) {
	if !at.IsZero() && (r.nextAt.IsZero() || at.Before(r.nextAt)) {
		r.nextAt = at
	}
}

// scheduleLoop runs the job each time the trigger falls due, until gen ends. It waits on a timer and on the wake of
// the machine, and each time looks at the wall clock again: a timer that did not count a sleep fires late, and a
// clock that was set back fires early, and neither moves a run. A due time that passed during a sleep runs once, at
// the wake; the due times between it and now are not run one by one.
func (s *Scheduler) scheduleLoop(id string, trigger Trigger, gen *generation) {
	for {
		wake := s.wakeSignal()
		now := s.clock.Now()
		next := trigger.nextAfter(now)
		if next.IsZero() {
			return
		}
		timer := s.clock.NewTicker(next.Sub(now))
		select {
		case <-gen.done:
			timer.Stop()
			return
		case <-s.ctx.Done():
			timer.Stop()
			return
		case <-timer.C():
		case <-wake:
		}
		timer.Stop()
		if s.clock.Now().Before(next) {
			continue
		}
		if !s.scheduleTick(id, trigger, gen) {
			return
		}
	}
}

// scheduleTick asks for a schedule run and moves the job's next-run time to the trigger's next due time, under one
// lock, so a view that sees the new time knows this tick was handled. A tick of triggers that a re-registration, a
// disable or a halt replaced does nothing, and reports false.
func (s *Scheduler) scheduleTick(id string, trigger Trigger, gen *generation) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.currentLocked(id, gen)
	if !ok {
		return false
	}
	_ = s.startLocked(id, ReasonSchedule, nil, false)
	if _, current := s.currentLocked(id, gen); current && r.runnable() {
		r.nextAt = trigger.nextAfter(s.clock.Now())
		s.notifyLocked()
		return true
	}
	return false
}
