package toolservers

// Outcome is what the invocation policy decides for one call.
type Outcome string

// Policy outcomes.
const (
	OutcomeRun           Outcome = "run"
	OutcomeAsk           Outcome = "ask"
	OutcomeAskDisclosure Outcome = "ask-disclosure"
	OutcomeRefuse        Outcome = "refuse"
)

// Refusal reasons shown to the caller. They are host text, never server text.
const (
	grantAccessRefusal    = "This extension needs your grant to use this tool"
	privateDataRefusal    = "This run read private data, so it cannot call MCP tools"
	backgroundGrantNeeded = "Background runs need a grant in MCP Servers"
)

// Decision is the policy's answer: run, ask the user (with the scopes the question may offer), ask for a one-shot
// disclosure approval, or refuse with a reason.
type Decision struct {
	Outcome Outcome
	Scopes  []GrantScope
	Reason  string
}

// Decide applies the invocation policy table of docs/mcp-plan.md section 5. Interactive callers are asked; a turn that
// read private data gets only a one-shot disclosure approval. Extension code and background runs need a stored grant,
// never prompt, and are refused outright after a private read.
func Decide(caller Caller, granted bool) Decision {
	switch {
	case caller.interactive() && caller.PrivateData:
		return Decision{Outcome: OutcomeAskDisclosure}
	case caller.interactive() && granted:
		return Decision{Outcome: OutcomeRun}
	case caller.interactive():
		return Decision{Outcome: OutcomeAsk, Scopes: []GrantScope{GrantForChat, GrantAlways}}
	case caller.PrivateData:
		return Decision{Outcome: OutcomeRefuse, Reason: privateDataRefusal}
	case granted:
		return Decision{Outcome: OutcomeRun}
	case caller.Kind == CallerBackground:
		return Decision{Outcome: OutcomeRefuse, Reason: backgroundGrantNeeded}
	}
	return Decision{Outcome: OutcomeRefuse, Reason: grantAccessRefusal}
}
