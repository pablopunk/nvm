package chat

import (
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
)

// run is one turn in flight. Its loop runs on its own goroutine; pending names the tool call that waits for the user's
// answer. Only the UI thread reads or writes pending and the fields that log the turn.
type run struct {
	turn *agent.Turn
	// number tells this turn apart from every other turn of the service, so an answer meant for one turn's call never
	// reaches a later turn's call with the same ID.
	number       uint64
	pending      string
	pendingToken string
	// pendingScopes are the lasting answers the waiting question offers.
	pendingScopes []string
	kind          Kind
	tier          Tier
	started       time.Time
	steps         int
	// extensionClaims reserves builder targets until this turn settles, including while cancellation drains.
	extensionClaims map[string]bool
	builderTurn     *BuilderTurn
	// reasoningSince is when the reasoning of the current model turn began; zero when none is open.
	reasoningSince time.Time
	// engine drives the turn when the chat has one; nil is the native loop.
	engine agent.Engine
}

// newRun wraps a started turn of a chat of kind on tier, begun at started.
func newRun(turn *agent.Turn, kind Kind, tier Tier, started time.Time) *run {
	return &run{turn: turn, kind: kind, tier: tier, started: started}
}

// stop cancels the turn. The loop reports what it had and ends.
func (r *run) stop() {
	r.turn.Cancel()
}
