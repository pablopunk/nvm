package jobs

import (
	"context"
	"errors"
	"time"
)

// Owner says who declared a job. Host jobs ship with the app; extension jobs come from an extension's commands.
type Owner string

const (
	OwnerHost      Owner = "host"
	OwnerExtension Owner = "extension"
)

// TriggerKind is how a job is started.
type TriggerKind string

const (
	// TriggerStartup runs the job once, Delay after it is registered.
	TriggerStartup TriggerKind = "startup"
	// TriggerInterval runs the job every Every, first after Delay (or Every when Delay is zero).
	TriggerInterval TriggerKind = "interval"
	// TriggerEvent runs the job when Scheduler.Emit names Event, after Debounce of quiet, at most MaxWait late.
	TriggerEvent TriggerKind = "event"
	// TriggerSchedule runs the job at a time of day (At) on the days of Days, by the wall clock of Zone. A run that fell
	// due while the app was closed or the machine slept runs once when it is back, unless Missed says skip.
	TriggerSchedule TriggerKind = "schedule"
)

// Events the scheduler emits itself. Extensions and host jobs may subscribe to them like any other event.
const (
	EventWake  = "wake"
	EventLogin = "login"
)

// MissedPolicy says what an interval job does at registration when a run fell due while the app was closed.
type MissedPolicy string

const (
	// MissedCatchUpOnce runs the job once, at the first trigger delay, and never more than once for the gap.
	MissedCatchUpOnce MissedPolicy = "catch-up-once"
	// MissedSkip waits for the next regular run.
	MissedSkip MissedPolicy = "skip"
)

// ContinuousHealthyRun is how long a continuous run must last before its failure no longer adds to the previous ones.
const ContinuousHealthyRun = time.Minute

// MinInterval floors interval triggers so that a typo cannot schedule a busy loop.
const MinInterval = time.Second

// Trigger declares one way a job starts. Fields not used by its Kind must stay zero.
type Trigger struct {
	Kind     TriggerKind   `json:"kind"`
	Delay    time.Duration `json:"delay,omitempty"`
	Every    time.Duration `json:"every,omitempty"`
	Missed   MissedPolicy  `json:"missed,omitempty"`
	Event    string        `json:"event,omitempty"`
	Debounce time.Duration `json:"debounce,omitempty"`
	MaxWait  time.Duration `json:"maxWait,omitempty"`
	// At is the time of day of a schedule trigger, as the time since midnight on that day's wall clock: 8h30m is 08:30.
	At time.Duration `json:"at,omitempty"`
	// Days are the days a schedule trigger runs on; the zero set means every day.
	Days Weekdays `json:"days,omitempty"`
	// Zone is the zone a schedule trigger's wall clock is read in. Nil means the zone of the scheduler's clock.
	Zone *time.Location `json:"-"`
}

// Budget bounds one job: how long a run may take and how many runs may start in a window.
type Budget struct {
	// Timeout is the longest a run may take before its context is cancelled. Zero means DefaultTimeout.
	Timeout time.Duration
	// MaxRuns is how many runs may start within Window. Zero means no limit. A run asked for over the limit waits,
	// with any later requests merged into it, until the window has room again; it is never dropped or a failure.
	MaxRuns int
	Window  time.Duration
}

// Backoff spaces the runs after a failure: the first failure waits Initial, each further one doubles it, up to Max.
// Zero fields mean DefaultBackoffInitial and DefaultBackoffMax.
type Backoff struct {
	Initial time.Duration
	Max     time.Duration
}

// HaltPolicy stops a job after Failures failed runs within Within, until the user enables it again. Zero fields mean
// DefaultHaltFailures within DefaultHaltWindow.
type HaltPolicy struct {
	Failures int
	Within   time.Duration
}

// Defaults for the fields a definition leaves at zero.
const (
	DefaultTimeout        = time.Minute
	DefaultBackoffInitial = 30 * time.Second
	DefaultBackoffMax     = 15 * time.Minute
	DefaultHaltFailures   = 3
	DefaultHaltWindow     = time.Minute
	maxHistory            = 20
)

// Payload is the data an event carries into a run. changedPaths entries merge across debounced events.
type Payload map[string]any

// Run is what a job's function receives: why it runs, the merged event payload and when it started.
type Run struct {
	ID        string
	Reason    string
	Payload   Payload
	StartedAt time.Time
}

// Definition declares one job. Register replaces a job with the same ID and keeps its persisted state.
type Definition struct {
	ID    string
	Title string
	Owner Owner
	Scope string
	// StartDisabled keeps the job off until the user enables it. Enabled jobs run their triggers.
	StartDisabled bool
	// AlwaysOn keeps a host job running whatever the job list says: SetEnabled refuses to turn it off, a saved "off"
	// is ignored, and failures back it off but never halt it. Use it for host work that a dedicated setting governs,
	// or that has no off switch, so a generic job control cannot silently stop it.
	AlwaysOn bool
	// Continuous marks a job whose run lasts until it is stopped, such as a watch. Its run has no timeout, turning
	// the job off or removing it cancels the run's context, and a failed run starts again when its backoff ends. A
	// run that failed after ContinuousHealthyRun counts as the first failure of a new streak. Run Now refuses a
	// continuous job that is already running.
	Continuous bool
	Triggers   []Trigger
	Budget     Budget
	Backoff    Backoff
	Halt       HaltPolicy
	// Instance names what Run acts for, such as one installation of an extension; it must be comparable. Registering
	// the job again with another Instance starts a new generation even when the schedule is the same: events queued,
	// debounced or kept past a backoff for the old instance are dropped, and its run in progress retires.
	Instance any
	// Run does the work. It must return when ctx is done; a run that ignores ctx holds the job until it returns.
	Run func(ctx context.Context, run Run) error
}

// Status is the state a job shows in the palette.
type Status string

const (
	StatusIdle       Status = "idle"
	StatusRunning    Status = "running"
	StatusSucceeded  Status = "succeeded"
	StatusFailed     Status = "failed"
	StatusBackingOff Status = "backing-off"
	StatusDisabled   Status = "disabled"
)

// Outcome is how one run ended.
type Outcome string

const (
	OutcomeSucceeded Outcome = "succeeded"
	OutcomeFailed    Outcome = "failed"
	// OutcomeSkipped is a run refused by a budget or prerequisite before its effect. It is not a failure.
	OutcomeSkipped Outcome = "skipped"
)

// HistoryEntry is one finished or refused run, newest first in Snapshot.History.
type HistoryEntry struct {
	StartedAt  time.Time     `json:"startedAt"`
	FinishedAt time.Time     `json:"finishedAt"`
	Duration   time.Duration `json:"duration"`
	Outcome    Outcome       `json:"outcome"`
	Reason     string        `json:"reason"`
	Error      string        `json:"error,omitempty"`
	// Retired marks a run whose triggers were replaced, disabled or removed before it returned. It is logged but never
	// restored as the job's last run.
	Retired bool `json:"retired,omitempty"`
}

// Snapshot is a copy of one job's state for views.
type Snapshot struct {
	ID       string
	Title    string
	Owner    Owner
	Scope    string
	Status   Status
	Enabled  bool
	AlwaysOn bool
	Halted   string
	Running  bool
	// QueuedReason is the reason of the run that waits behind the running one, such as "event:app.launched", or
	// empty when none waits.
	QueuedReason string
	// QueuedUntil is when the waiting run may start, when a backoff or the run budget holds it; zero otherwise.
	QueuedUntil  time.Time
	Triggers     []Trigger
	Runs         int
	Failures     int
	Consecutive  int
	LastReason   string
	LastStarted  time.Time
	LastFinished time.Time
	LastDuration time.Duration
	LastError    string
	NextRunAt    time.Time
	BackoffUntil time.Time
	History      []HistoryEntry
}

// Errors returned by the scheduler's controls.
var (
	ErrUnknownJob        = errors.New("jobs: no job with that id")
	ErrDisabled          = errors.New("jobs: the job is disabled")
	ErrAlwaysOn          = errors.New("jobs: the job is always on and cannot be disabled")
	ErrClosed            = errors.New("jobs: the scheduler is closed")
	ErrInvalidDefinition = errors.New("jobs: invalid definition")
	ErrAlreadyRunning    = errors.New("jobs: the job is already running")
)
