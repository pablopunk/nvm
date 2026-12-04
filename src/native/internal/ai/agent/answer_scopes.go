package agent

import "context"

// AnswerScope is a lasting answer an approval question may offer besides allowing once. The tool that asks names the
// scopes it can keep, and the chat offers exactly those.
type AnswerScope string

// Lasting answers a question may offer.
const (
	AnswerForChat AnswerScope = "chat"
	AnswerAlways  AnswerScope = "always"
)

// Answer is the user's reply to one approval question. Scope is empty for an allow once and for a refusal.
type Answer struct {
	Allowed bool
	Scope   AnswerScope
}

// ScopedSubCall is a nested call that can offer lasting answers. AskScoped shows the question with scopes and returns the
// user's answer; a scope the question did not offer never comes back.
type ScopedSubCall interface {
	SubCall
	AskScoped(ctx context.Context, scopes []AnswerScope) (Answer, error)
}

// pendingQuestion is one question the turn waits on, with the lasting answers it offered.
type pendingQuestion struct {
	answer chan Answer
	scopes []AnswerScope
}

func (q pendingQuestion) offers(scope AnswerScope) bool {
	if scope == "" {
		return true
	}
	for _, offered := range q.scopes {
		if offered == scope {
			return true
		}
	}
	return false
}
