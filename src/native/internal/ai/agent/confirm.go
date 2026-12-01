package agent

import (
	"bytes"
	"encoding/json"

	"github.com/pablopunk/nvm/native/internal/backend"
)

// Waiver lets a confirming call run without its question when the host already holds the user's word for exactly that
// call, such as the one launch the user's current message asks for. A waiver is spent by the call it lets through. It
// returns the tool that runs in place of the call's tool, bound to exactly what the waiver checked, so a lookup between
// the check and the run cannot change what runs.
type Waiver interface {
	Waive(call backend.ToolCall, tool Tool) (Tool, bool)
}

// refusalScope names a call by its tool and the resource it acts on. A tool that names its resource, in the form its run
// acts on, makes every spelling of one resource share one answer; any other tool is named by its canonical arguments.
func refusalScope(call backend.ToolCall, tool Tool) string {
	arguments := json.RawMessage(normalizedArguments(call.Function.Arguments))
	if tool.Resource != nil {
		if resource, ok := tool.Resource(arguments); ok {
			return "call|" + call.Function.Name + "|resource|" + resource
		}
	}
	return "call|" + call.Function.Name + "|" + CanonicalArguments(arguments)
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

// confirm settles a confirming call before it runs. It reports whether the call may run, the tool that runs it, and the
// result to report when it may not: a call on a resource the user refused earlier in the turn fails without asking, a
// waived call runs the waiver's bound tool without asking, and every other call waits for the user.
func (r *turnRun) confirm(call backend.ToolCall, tool Tool, info CallInfo) (callResult, Tool, bool) {
	scope := refusalScope(call, tool)
	if allowed, answered := r.answers.Earlier(scope); answered && !allowed {
		return callResult{status: CallRefused, result: "The user already refused this exact tool call in this turn, so it was not asked again and did not run. Do not try it again.",
			outcome: "Refused by you earlier"}, tool, false
	}
	if r.setup.Waiver != nil {
		if waived, ok := r.setup.Waiver.Waive(call, tool); ok {
			return callResult{}, waived, true
		}
	}
	asked := r.setup.Clock.Now()
	allowed, cancelled := r.await(r.ctx, call.ID, info)
	r.waited.Add(int64(r.setup.Clock.Now().Sub(asked)))
	switch {
	case cancelled:
		return callResult{status: CallCancelled, result: abandonedResult, outcome: "Stopped before it ran"}, tool, false
	case !allowed:
		r.answers.Keep(scope, false)
		return callResult{status: CallRefused, result: "The user did not allow this tool call.", outcome: "Refused by you"}, tool, false
	}
	return callResult{}, tool, true
}
