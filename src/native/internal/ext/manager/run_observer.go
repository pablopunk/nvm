package manager

import "context"

// RunOutcome is the domain-level result of one extension run.
type RunOutcome string

const (
	RunOutcomeSuccess   RunOutcome = "success"
	RunOutcomeFailed    RunOutcome = "failed"
	RunOutcomeCancelled RunOutcome = "cancelled"
	RunOutcomeTimedOut  RunOutcome = "timed_out"
	// RunOutcomeRefused is a run whose command line arguments were refused before its handler ran: nothing ran.
	RunOutcomeRefused RunOutcome = "refused"
)

// RunObserver optionally observes extension runs without receiving extension or result details.
type RunObserver interface {
	BeginRun(context.Context) (context.Context, func(RunOutcome))
}
