package agent

import (
	"bytes"
	"encoding/json"

	"github.com/pablopunk/nvm/native/internal/backend"
)

// refusalScope names a call by its tool and what it acts on. A call whose tool prepared its target makes every spelling
// of one target share one answer; any other call is named by its canonical arguments.
func refusalScope(call backend.ToolCall, prepared Prepared) string {
	if prepared.Target != "" {
		return "call|" + call.Function.Name + "|target|" + prepared.Target
	}
	return "call|" + call.Function.Name + "|" + CanonicalArguments(json.RawMessage(normalizedArguments(call.Function.Arguments)))
}

// CanonicalArguments is a call's arguments with their keys sorted and their spacing removed, so two spellings of one
// call name one resource. Arguments that are not JSON are returned as they are.
func CanonicalArguments(args json.RawMessage) string {
	trimmed := bytes.TrimSpace(args)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "{}"
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil {
		return string(trimmed)
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return string(trimmed)
	}
	return string(canonical)
}

// confirm settles a confirming call before it runs. It reports whether the call may run and the result to report when
// it may not: a call on a target the user refused earlier in the turn fails without asking, and every other call waits
// for the user.
func (r *turnRun) confirm(call backend.ToolCall, prepared Prepared, info CallInfo) (callResult, bool) {
	scope := refusalScope(call, prepared)
	if allowed, answered := r.answers.LookupDecision(scope); answered && !allowed {
		return callResult{status: CallRefused, result: "The user already refused this exact tool call in this turn, so it was not asked again and did not run. Do not try it again.",
			outcome: "Refused by you earlier"}, false
	}
	asked := r.setup.Clock.Now()
	answer, cancelled := r.await(r.ctx, call.ID, info)
	r.waited.Add(int64(r.setup.Clock.Now().Sub(asked)))
	switch {
	case cancelled:
		return stoppedBeforeItRan(), false
	case !answer.Allowed:
		r.answers.RememberDecision(scope, false)
		return callResult{status: CallRefused, result: "The user did not allow this tool call.", outcome: "Refused by you"}, false
	}
	return callResult{}, true
}

// stoppedBeforeItRan is how a call ends that the turn's cancellation reached before it ran.
func stoppedBeforeItRan() callResult {
	return callResult{status: CallCancelled, result: abandonedResult, outcome: "Stopped before it ran"}
}
