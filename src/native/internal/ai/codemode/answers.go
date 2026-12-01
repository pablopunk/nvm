package codemode

import (
	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// answerScope names exactly what one answer of the user covers: the operation, the scope the rule names, and the
// resource the call's arguments name, in canonical form. Another resource, or the same operation with other arguments,
// is a different question.
func answerScope(k key, scope string, call protocol.ServiceCall) string {
	return k.service + "." + k.op + "|" + scope + "|" + agent.CanonicalArguments(call.Args)
}

// earlierAnswer is the user's answer to the same question earlier in this turn, when there was one the gate keeps. Every
// program of the turn shares the answers, so a refusal in one program holds in the next.
func (g *gate) earlierAnswer(scope string) (allowed, answered bool) {
	return g.answers.LookupDecision(answerKey(scope))
}

// answerKey keeps a program call's answers apart from the turn's own tool calls in the answers they share.
func answerKey(scope string) string {
	return "program|" + scope
}

// keepAnswer remembers a decline of any class, so the turn never asks the same question twice after a no, and an allow
// only for a class whose one allow covers the repeats of the exact call.
func (g *gate) keepAnswer(class Class, scope string, answer outcome) {
	switch {
	case answer == outcomeDeclined:
		g.answers.RememberDecision(answerKey(scope), false)
	case answer == outcomeRan && class.allowCoversRepeats():
		g.answers.RememberDecision(answerKey(scope), true)
	}
}
