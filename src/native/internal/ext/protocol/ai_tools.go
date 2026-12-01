package protocol

import (
	"encoding/json"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// The tools service lists and calls the AI tools of enabled extensions.
const (
	ServiceTools = "tools"
	OpCall       = "call"
)

// ToolCallArgs names a tool of an extension and its JSON arguments.
type ToolCallArgs struct {
	ExtensionID string          `json:"extensionId"`
	Tool        string          `json:"tool"`
	Args        json.RawMessage `json:"args,omitempty"`
}

// ToolPlan is a tool call the host prepared before anyone approves it, from host data alone: the tool with the class
// the host enforces, and the arguments as the host checked them. No extension code runs to make it. Host-only;
// extensions never read it.
type ToolPlan struct {
	Tool api.AIToolRecord
	Args json.RawMessage
}

// AIToolAsksEachTime reports whether every call of class waits for the user's answer, and runs only once per answer.
func AIToolAsksEachTime(class api.AIToolClass) bool {
	return class == api.AIToolDestructive || class == api.AIToolExternal || class == api.AIToolSetting
}

// AIToolInvocation carries a tool call to the extension: the tool's name in Ref.ID and its JSON arguments in Value.
func AIToolInvocation(call api.AIToolCall) *api.Invocation {
	return &api.Invocation{Ref: api.ActionRef{ID: call.Name}, Value: string(call.Args)}
}

// AIToolCallOf reads the tool call AIToolInvocation carried.
func AIToolCallOf(invocation *api.Invocation) api.AIToolCall {
	if invocation == nil {
		return api.AIToolCall{}
	}
	return api.AIToolCall{Name: invocation.Ref.ID, Args: json.RawMessage(invocation.Value)}
}

// Question is the approval question of the call, which the host writes from the declaration and the checked arguments:
// the extension's title, the tool's name and every argument by name with its whole JSON value. The host's compact row
// clips it; the full request shows all of it.
func (p ToolPlan) Question() string {
	return p.Tool.ExtensionTitle + ": Use “" + p.Tool.Name + "” " + argumentsInWords(p.Args)
}

// argumentsInWords is each argument as name and JSON value, in name order, or "with no arguments".
func argumentsInWords(args json.RawMessage) string {
	var values map[string]json.RawMessage
	if json.Unmarshal(args, &values) != nil || len(values) == 0 {
		return "with no arguments"
	}
	parts := make([]string, 0, len(values))
	for _, name := range sortedNames(values) {
		parts = append(parts, name+" "+CanonicalJSON(values[name]))
	}
	return "with " + strings.Join(parts, ", ")
}

// EffectBinding is what the user allowed when they allowed a tool call: the extension at its source revision, the tool,
// its canonical arguments and the class the host enforced. The tool and its arguments are the call's target.
func (p ToolPlan) EffectBinding() EffectBinding {
	return EffectBinding{ExtensionID: p.Tool.ExtensionID, Revision: p.Tool.Revision, Tool: p.Tool.Name,
		Args: CanonicalJSON(p.Args), Class: p.Tool.Class}
}
