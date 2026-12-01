package main

import (
	"encoding/json"
	"sync"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/ext/program"
)

// dryRunPolicy lets only the capability index run, which reads nothing of the user's. Every other call is recorded and
// refused, so an evaluation changes nothing on the computer or in the account's data. A program is checked by the same
// checker run_program uses before it is refused, so the record says whether it would have been accepted.
type dryRunPolicy struct {
	mu    sync.Mutex
	calls []recordedCall
}

// recordedCall is one tool call the model made.
type recordedCall struct {
	Tool string `json:"tool"`
	// Code is the program of a run_program call.
	Code string `json:"code,omitempty"`
	// Accepted says whether the checker accepted the program; CheckError says why it did not.
	Accepted   bool   `json:"accepted,omitempty"`
	CheckError string `json:"checkError,omitempty"`
	Arguments  string `json:"arguments,omitempty"`
}

func (p *dryRunPolicy) Decide(call backend.ToolCall, _ agent.Tool) agent.Decision {
	record := recordedCall{Tool: call.Function.Name}
	decision := agent.Refuse("this is an evaluation: the call was recorded and not run; tell the user what it would have done")
	switch call.Function.Name {
	case codemode.CapabilitiesToolName:
		decision = agent.Decision{Allow: true}
		record.Arguments = call.Function.Arguments
	case codemode.ToolName:
		record.Code, record.Accepted, record.CheckError = checkProgram(call.Function.Arguments)
	default:
		record.Arguments = call.Function.Arguments
	}
	p.mu.Lock()
	p.calls = append(p.calls, record)
	p.mu.Unlock()
	return decision
}

func checkProgram(arguments string) (code string, accepted bool, checkError string) {
	var in struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal([]byte(arguments), &in); err != nil {
		return "", false, err.Error()
	}
	if _, err := program.Prepare(in.Code); err != nil {
		return in.Code, false, err.Error()
	}
	return in.Code, true, ""
}

func (p *dryRunPolicy) recorded() []recordedCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]recordedCall(nil), p.calls...)
}
