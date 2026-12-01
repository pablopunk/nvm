package agent

import (
	"context"
	"sync"
)

// Answers are the user's answers in one turn, by the scope each answer covers. Every confirming call of the turn shares
// them: the turn's own tool calls and the nested calls of every program the turn runs, so a refusal holds for the rest of
// the turn wherever the same operation comes back.
type Answers struct {
	mu      sync.Mutex
	answers map[string]bool
}

// LookupDecision is the answer the user gave to scope earlier in the turn, when there is one.
func (a *Answers) LookupDecision(scope string) (allowed, answered bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	allowed, answered = a.answers[scope]
	return allowed, answered
}

// RememberDecision remembers the user's answer to scope for the rest of the turn.
func (a *Answers) RememberDecision(scope string, allowed bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.answers == nil {
		a.answers = map[string]bool{}
	}
	a.answers[scope] = allowed
}

type answersKey struct{}

// WithAnswers returns ctx carrying the turn's answers. The agent package sets it for every tool run; tests of a tool set
// it to share answers between runs.
func WithAnswers(ctx context.Context, answers *Answers) context.Context {
	return context.WithValue(ctx, answersKey{}, answers)
}

// AnswersFrom returns the answers of the running tool's turn, or nil when the tool runs outside a turn.
func AnswersFrom(ctx context.Context) *Answers {
	answers, _ := ctx.Value(answersKey{}).(*Answers)
	return answers
}
