package builder

import (
	"context"
	"encoding/json"
	"sync/atomic"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
)

// guideToolName is the tool a conversation reads the builder's instructions with before it writes a new extension.
const guideToolName = "read_extension_guide"

// guideFirstText refuses a write from a conversation that has not read the guide in this turn.
const guideFirstText = "Call " + guideToolName + " in this turn before writing an extension, then write it by its rules."

// privateTurnText refuses a write in a turn that read private data: an extension runs code whose effects the host cannot
// see, so it could carry what the turn read off the computer.
const privateTurnText = "this turn read private data, so it writes no extension: say so, and the user can ask again in a new message"

// guideMaxBytes bounds the guide a turn reads in one result, above the turn's usual limit on a tool's text: the rules
// and the terse reference must arrive whole, as they did in a builder chat's instruction.
const guideMaxBytes = 96 << 10

var noArguments = json.RawMessage(`{"type":"object","properties":{},"additionalProperties":false}`)

// guideRead records whether one turn read the guide.
type guideRead struct {
	read atomic.Bool
}

// Guide is the builder's instructions with the installed extensions: what a conversation bound to no extension reads
// before it writes one, and what a bound conversation's instruction carries.
func (w *Workshop) Guide() string {
	return instructionsText + "\n\n" + installedSection(w.extensions.Catalog())
}

// guideTool returns the guide and records that this turn read it.
func (w *Workshop) guideTool(guide *guideRead) agent.Tool {
	return agent.Tool{
		Name: guideToolName,
		Description: "Read how to write a Nevermind extension: the rules, the typed API reference and the installed extensions. " +
			"Call it before writing a new extension with write_extension; read an installed extension that already gets the data to reuse its way.",
		Label:          "Reading the extension guide",
		Schema:         noArguments,
		MaxOutputBytes: guideMaxBytes,
		Run: func(context.Context, json.RawMessage) (agent.Result, error) {
			guide.read.Store(true)
			return agent.Result{Text: w.Guide()}, nil
		},
	}
}
