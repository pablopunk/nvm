package codemode

import (
	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// privateTurnRefusal is what the model reads of extension code the gate refused after the turn read private data.
const privateTurnRefusal = "extension tools are unavailable after reading private data in this turn"

func always(*gate) bool { return true }

// startsExtensionCodeAfterPrivateRead reports whether the call would run an extension's own code in a turn that has
// read private data. The host cannot see what that code sends where, so whatever the extension's origin it does not run.
func (g *gate) startsExtensionCodeAfterPrivateRead(r rule) bool {
	return r.startsExtensionCode != nil && g.privateData.WasRead() && r.startsExtensionCode(g)
}

// refuseAfterPrivateRead ends the call unasked and unrun, and tells the program why.
func (g *gate) refuseAfterPrivateRead(r rule, call protocol.ServiceCall, step agent.SubCall) protocol.ServiceReply {
	step.End(agent.CallRefused, "Not after private data", "This chat read private data, so extension code does not run in this turn.")
	g.record(entry{r.class, outcomeRefused, lowerFirst(r.journalSubject(g, call)) + ": refused, as " + privateTurnRefusal})
	return failure(api.CodePermission, privateTurnRefusal)
}

// disclosesPrivateData reports whether the call is a durable write of host content in a turn that read private data.
func (g *gate) disclosesPrivateData(r rule) bool {
	return r.disclosesInPrivateTurn && g.privateData.WasRead()
}

// disclosureLabelled is a call's question, opened with the disclosure label when the call can disclose private data.
func disclosureLabelled(detail string, disclosure bool) string {
	if !disclosure {
		return detail
	}
	return agent.PrivateTurnDisclosure + detail
}

// noteWhatTheCallRead records a sensitive read the services answered, for the turn and for this run's result.
func (g *gate) noteWhatTheCallRead(r rule) {
	if r.class == ClassSensitiveRead {
		g.noteAPrivateRead()
	}
}

// noteAPrivateRead records that a call of this run read private data, for the turn and for this run's result.
func (g *gate) noteAPrivateRead() {
	g.privateData.MarkRead()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.readPrivateData = true
}

// ranPrivateRead reports whether a call of this run read private data, which makes the run's result and errors private.
func (g *gate) ranPrivateRead() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.readPrivateData
}
