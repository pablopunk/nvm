package jobs

import (
	"context"
	"slices"
	"time"
)

// queuedRun is the job's pending run (pending_work.go): the work asked for that has not started, with its reason, merged
// payload and the generation of the triggers that asked for it. It starts only while that generation is still installed.
type queuedRun struct {
	reason  string
	payload Payload
	gen     *generation
	// manual keeps a queued Run Now a manual run: it ignores the backoff when it starts.
	manual bool
}

// pendingEvent is a debounced event that has not fired yet. Closing stop cancels its timer.
type pendingEvent struct {
	firstAt time.Time
	stop    chan struct{}
	payload Payload
}

// record is the scheduler's state for one job. Every field is guarded by the scheduler's lock.
type record struct {
	def         Definition
	userEnabled *bool
	halted      string
	running     bool
	pending     *queuedRun
	// attemptStop and attemptAt are the one next-attempt timer: armed while a backoff or the run budget holds the
	// pending run, for when it may start.
	attemptStop chan struct{}
	attemptAt   time.Time
	gen         *generation
	// removed marks a job that was unregistered while a run still held it. The record stays, hidden from every
	// listing and control, until that run returns, so a new registration with the same ID waits behind it.
	removed bool
	events  map[int]*pendingEvent
	// runGen is the generation the run in progress started under, nil when none runs. A run whose generation is no
	// longer installed is retiring: it holds the job until it returns, and its outcome is dropped. cancelRun ends the
	// run of a continuous job.
	runGen    *generation
	cancelRun context.CancelFunc
	nextAt    time.Time

	backoffUntil time.Time
	startTimes   []time.Time
	failureTimes []time.Time
	consecutive  int

	runs, failures int
	lastReason     string
	lastStarted    time.Time
	lastFinished   time.Time
	lastDuration   time.Duration
	lastOutcome    Outcome
	lastError      string
	history        []HistoryEntry
}

// newRecord restores a job from its saved state. The last run is read back from the history, so the job shows what
// it did before the restart.
func newRecord(def Definition, saved JobState) *record {
	r := &record{
		def:         def,
		userEnabled: saved.Enabled,
		halted:      saved.Halted,
		runs:        saved.Runs,
		failures:    saved.Failures,
		events:      map[int]*pendingEvent{},
		history:     slices.Clone(saved.History),
	}
	r.history = r.history[:min(len(r.history), maxHistory)]
	r.restoreLastRun()
	return r
}

// restoreLastRun copies the newest run of the job's own triggers that executed into the last-run fields. Skipped runs
// never executed, and retired runs belonged to triggers that were replaced.
func (r *record) restoreLastRun() {
	r.lastReason, r.lastError = "", ""
	r.lastStarted, r.lastFinished = time.Time{}, time.Time{}
	r.lastDuration, r.lastOutcome = 0, ""
	for _, entry := range r.history {
		if entry.Outcome == OutcomeSkipped || entry.Retired {
			continue
		}
		r.lastReason, r.lastStarted, r.lastFinished = entry.Reason, entry.StartedAt, entry.FinishedAt
		r.lastDuration, r.lastOutcome, r.lastError = entry.Duration, entry.Outcome, entry.Error
		return
	}
}

// enabled is the user's choice, or the definition's default when the user has not chosen. An always-on job is on.
func (r *record) enabled() bool {
	if r.def.AlwaysOn {
		return true
	}
	if r.userEnabled != nil {
		return *r.userEnabled
	}
	return !r.def.StartDisabled
}

// runnable reports whether triggers and runs may happen: enabled and not halted by a failure policy.
func (r *record) runnable() bool {
	return !r.removed && r.enabled() && r.halted == ""
}

// status is what the palette shows for the job at now.
func (r *record) status(now time.Time) Status {
	switch {
	case !r.runnable():
		return StatusDisabled
	case r.running:
		return StatusRunning
	case r.attemptStop != nil && now.Before(r.backoffUntil):
		return StatusBackingOff
	case r.lastOutcome == OutcomeFailed:
		return StatusFailed
	case r.lastOutcome == OutcomeSucceeded:
		return StatusSucceeded
	default:
		return StatusIdle
	}
}

// snapshot copies the job's state for a view.
func (r *record) snapshot(now time.Time) Snapshot {
	owner := r.def.Owner
	if owner == "" {
		owner = OwnerHost
	}
	return Snapshot{
		ID:           r.def.ID,
		Title:        r.def.Title,
		Owner:        owner,
		Scope:        r.def.Scope,
		Status:       r.status(now),
		Enabled:      r.enabled(),
		AlwaysOn:     r.def.AlwaysOn,
		Halted:       r.halted,
		Running:      r.running,
		QueuedReason: r.queuedReason(),
		QueuedUntil:  r.attemptAt,
		Triggers:     slices.Clone(r.def.Triggers),
		Runs:         r.runs,
		Failures:     r.failures,
		Consecutive:  r.consecutive,
		LastReason:   r.lastReason,
		LastStarted:  r.lastStarted,
		LastFinished: r.lastFinished,
		LastDuration: r.lastDuration,
		LastError:    r.lastError,
		NextRunAt:    r.nextAt,
		BackoffUntil: r.backoffUntil,
		History:      slices.Clone(r.history),
	}
}

// queuedReason is the reason of the run of the current generation that waits behind the running one, or "".
func (r *record) queuedReason() string {
	if r.pending == nil || r.pending.gen != r.gen {
		return ""
	}
	return r.pending.reason
}

// persisted is the part of the job that survives a restart.
func (r *record) persisted() JobState {
	return JobState{
		Enabled:  r.userEnabled,
		Halted:   r.halted,
		Runs:     r.runs,
		Failures: r.failures,
		History:  slices.Clone(r.history),
	}
}
