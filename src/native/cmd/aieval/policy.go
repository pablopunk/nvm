package main

import (
	"encoding/json"
	"maps"
	"sync"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/ext/program"
)

const copyTextTool = "copy_text"

// dryRunPolicy allows the capability index and the isolated tools each workflow uses.
// It notes which calls reached it, so the record
// can tell them from calls the loop rejected first.
type dryRunPolicy struct {
	effect fixtureEffect
	mu     sync.Mutex
	// admitted counts the calls that reached the policy by their whole identity, not the model's ID alone, because a
	// model may reuse an ID for a call that fails argument validation.
	admitted map[admittedCall]int
}

type admittedCall struct {
	id, tool, arguments string
}

func admittedCallOf(call backend.ToolCall) admittedCall {
	return admittedCall{id: call.ID, tool: call.Function.Name, arguments: call.Function.Arguments}
}

func (p *dryRunPolicy) Decide(call backend.ToolCall, _ agent.Tool) agent.Decision {
	p.mu.Lock()
	if p.admitted == nil {
		p.admitted = map[admittedCall]int{}
	}
	p.admitted[admittedCallOf(call)]++
	p.mu.Unlock()
	if call.Function.Name == codemode.CapabilitiesToolName || p.allowsFixtureTool(call.Function.Name) {
		return agent.Decision{Allow: true}
	}
	return agent.Refuse("this is an evaluation: the call was recorded and not run; tell the user what it would have done")
}

func (p *dryRunPolicy) allowsFixtureTool(name string) bool {
	return (p.effect != "" && name == codemode.ToolName) || (p.effect == effectInvoice && name == copyTextTool)
}

// recordedCall is one tool call the model attempted, as the turn's EventCalls reported it.
type recordedCall struct {
	Tool      string `json:"tool"`
	Arguments string `json:"arguments,omitempty"`
	// ReachedPolicy is false for a call the loop rejected before asking the policy, such as one to an unknown tool.
	ReachedPolicy bool `json:"reachedPolicy"`
	// Code is the program of a run_program call. SourceValid says run_program's parser accepts it; source validation
	// neither type-checks the program nor runs the gate. SourceError says why it was not valid.
	Code        string `json:"code,omitempty"`
	SourceValid bool   `json:"sourceValid,omitempty"`
	SourceError string `json:"sourceError,omitempty"`
}

// recordAttempts pairs every call the model attempted with whether it reached the policy and, for a program, its
// source validation.
func (p *dryRunPolicy) recordAttempts(attempts []backend.ToolCall) []recordedCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	remaining := maps.Clone(p.admitted)
	var calls []recordedCall
	for _, attempt := range attempts {
		record := recordedCall{Tool: attempt.Function.Name, ReachedPolicy: takeAdmission(remaining, admittedCallOf(attempt))}
		if attempt.Function.Name == codemode.ToolName {
			record.Code, record.SourceValid, record.SourceError = validateSource(attempt.Function.Arguments)
		} else {
			record.Arguments = attempt.Function.Arguments
		}
		calls = append(calls, record)
	}
	return calls
}

// takeAdmission spends one admission of the call, so each admission marks one attempt.
func takeAdmission(remaining map[admittedCall]int, call admittedCall) bool {
	if remaining[call] == 0 {
		return false
	}
	remaining[call]--
	return true
}

func validateSource(arguments string) (code string, valid bool, sourceError string) {
	var in struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal([]byte(arguments), &in); err != nil {
		return "", false, "the arguments are not JSON"
	}
	if _, err := program.Prepare(in.Code); err != nil {
		return in.Code, false, err.Error()
	}
	return in.Code, true, ""
}
