package agent

import (
	"context"
	"encoding/json"

	"github.com/pablopunk/nvm/native/internal/backend"
)

// abandonedResult is what the model reads for a call the turn stopped before it ran, so the transcript stays valid.
const abandonedResult = "Tool call was not run because the turn was cancelled."

// callResult is how one call ended: its status, the text the model reads and the line the transcript shows. private
// marks a result or failure that holds private data, which the model reads in this turn only.
type callResult struct {
	status   CallStatus
	result   string
	outcome  string
	private  bool
	pictures []Picture
}

// runCalls executes calls in order, one tool message each. It reports false when the turn was cancelled; the calls
// after the cancelled one are then reported as cancelled, so every call ends with one tool_end event.
func (r *turnRun) runCalls(calls []backend.ToolCall) bool {
	pictures := make([][]Picture, len(calls))
	for index, call := range calls {
		if r.pastDeadline() || r.ctx.Err() != nil {
			r.abandon(calls[index:])
			r.finish(r.endEvent())
			return false
		}
		outcome := r.runCall(call)
		if outcome.status == CallCancelled {
			r.abandon(calls[index+1:])
			r.finish(r.endEvent())
			return false
		}
		r.messages = append(r.messages, toolMessage(call.ID, outcome.result))
		pictures[index] = outcome.pictures
	}
	if message, ok := picturesMessage(calls, pictures); ok {
		r.messages = append(r.messages, message)
	}
	return true
}

// runCall reports one call from start to end: tool_start, any approval, then tool_end. It is the one dispatch every
// engine's calls pass, so a call that arrives after the turn was stopped, such as one an external engine had queued,
// ends cancelled before it is checked, asked or run.
func (r *turnRun) runCall(call backend.ToolCall) callResult {
	tool, known := r.setup.Tools.Lookup(call.Function.Name)
	info := callInfoOf(call, tool, known)
	if r.ctx.Err() != nil {
		r.emit(Event{Kind: EventToolStart, Call: info})
		outcome := stoppedBeforeItRan()
		r.emit(Event{Kind: EventToolEnd, Call: info, Status: outcome.status, Result: outcome.result, Outcome: outcome.outcome})
		return outcome
	}
	prepared, failure := r.check(call, tool, known)
	if prepared.Input != "" {
		info.Input, info.PrivateInput = prepared.Input, prepared.PrivateInput
	}
	if r.disclosesPrivateData(tool) {
		info.Input = PrivateTurnDisclosure + info.Input
	}
	r.emit(Event{Kind: EventToolStart, Call: info})
	outcome := failure
	if outcome == nil {
		decided := r.decideAndRun(call, tool, prepared, info)
		outcome = &decided
	}
	r.emit(Event{Kind: EventToolEnd, Call: info, Status: outcome.status, Result: outcome.result, Outcome: outcome.outcome, Private: outcome.private})
	return *outcome
}

// abandon reports the calls a cancelled turn did not run, and answers each one for the transcript.
func (r *turnRun) abandon(calls []backend.ToolCall) {
	for _, call := range calls {
		tool, known := r.setup.Tools.Lookup(call.Function.Name)
		info := callInfoOf(call, tool, known)
		r.emit(Event{Kind: EventToolStart, Call: info})
		r.emit(Event{Kind: EventToolEnd, Call: info, Status: CallCancelled, Result: abandonedResult, Outcome: "Stopped before it ran"})
	}
}

// check settles a call in the order the host promises before anyone is asked: the tool must exist, its arguments must
// match the schema, the policy must allow it, and a tool that prepares its target must resolve it. It returns the
// prepared call, or the result of a call that fails here.
func (r *turnRun) check(call backend.ToolCall, tool Tool, known bool) (Prepared, *callResult) {
	if !known {
		return Prepared{}, &callResult{status: CallFailed, result: call.Function.Name + " is not a registered tool", outcome: "Unknown tool"}
	}
	if err := argumentsRefusal(call.Function.Arguments); err != nil {
		return Prepared{}, &callResult{status: CallFailed, result: "tool arguments must be one unambiguous JSON object: " + err.Error(), outcome: "Invalid arguments"}
	}
	arguments := json.RawMessage(normalizedArguments(call.Function.Arguments))
	if !isJSONObject(string(arguments)) {
		return Prepared{}, &callResult{status: CallFailed, result: "tool arguments must be a JSON object", outcome: "Invalid arguments"}
	}
	if err := ValidateArguments(tool.Schema, arguments); err != nil {
		return Prepared{}, &callResult{status: CallFailed, result: err.Error(), outcome: "Invalid arguments"}
	}
	if decision := r.setup.Policy.Decide(call, tool); !decision.Allow {
		return Prepared{}, &callResult{status: CallRefused, result: "tool call refused: " + decision.Reason, outcome: "Refused: " + decision.Reason}
	}
	if tool.Prepare == nil {
		return Prepared{}, nil
	}
	prepared, err := r.prepareWithin(tool, arguments)
	if r.ctx.Err() != nil {
		stopped := stoppedBeforeItRan()
		return Prepared{}, &stopped
	}
	if err != nil {
		return Prepared{}, &callResult{status: CallFailed, result: err.Error(), outcome: "Failed: " + err.Error()}
	}
	return prepared, nil
}

// decideAndRun runs a checked call: the user must allow it when the tool asks, the turn must still be live, and only
// then does it run, on what the tool prepared when it prepared anything.
func (r *turnRun) decideAndRun(call backend.ToolCall, tool Tool, prepared Prepared, info CallInfo) callResult {
	if tool.Confirm || r.disclosesPrivateData(tool) {
		if refusal, allowed := r.confirm(call, prepared, info); !allowed {
			return refusal
		}
	}
	if r.ctx.Err() != nil {
		return stoppedBeforeItRan()
	}
	if prepared.Run != nil {
		tool.Run = prepared.Run
	}
	return r.run(tool, json.RawMessage(normalizedArguments(call.Function.Arguments)), info)
}

// await asks the user to allow a call and waits for the answer or the end of ctx, which is the turn's context or one
// derived from it. info.Scopes are the lasting answers the question offers.
func (r *turnRun) await(ctx context.Context, callID string, info CallInfo) (answer Answer, cancelled bool) {
	answers := make(chan Answer, 1)
	r.turn.mu.Lock()
	r.turn.waiting[callID] = pendingQuestion{answer: answers, scopes: info.Scopes}
	r.turn.mu.Unlock()
	r.emit(Event{Kind: EventApproval, Call: info})
	select {
	case answer := <-answers:
		return answer, false
	case <-ctx.Done():
		r.turn.mu.Lock()
		delete(r.turn.waiting, callID)
		r.turn.mu.Unlock()
		return Answer{}, true
	}
}

// toolMessage is the transcript entry that answers a call.
func toolMessage(callID, text string) backend.Message {
	return backend.Message{Role: backend.RoleTool, ToolCallID: callID, Content: backend.TextContent(text)}
}

// UnknownToolName and unknownToolLabel name a call to a tool outside the catalog in its row, in place of the name the
// model wrote, which can carry data the model read.
const (
	UnknownToolName  = "unknown_tool"
	unknownToolLabel = "Unknown tool"
)

// callInfoOf describes a call for the events: its catalog name and label, and the summary of its arguments when the
// tool gives one.
func callInfoOf(call backend.ToolCall, tool Tool, known bool) CallInfo {
	info := CallInfo{ID: call.ID, Name: UnknownToolName, Label: unknownToolLabel}
	if !known {
		return info
	}
	info.Name, info.Label = call.Function.Name, tool.Label
	arguments := normalizedArguments(call.Function.Arguments)
	if tool.Summarize != nil && isJSONObject(arguments) {
		info.Input = tool.Summarize(json.RawMessage(arguments))
	}
	return info
}

// disclosesPrivateData reports whether a call of tool can send out private data the turn read.
func (r *turnRun) disclosesPrivateData(tool Tool) bool {
	return tool.DisclosesInPrivateTurn && r.private.WasRead()
}
