package protocol

import (
	"context"
	"encoding/json"
	"fmt"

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

// ToolPlan is a tool call the host prepared before anyone approves it: the tool with the class the host enforces, and
// the arguments as the host checked them, and the line the extension wrote for what the call will do. Host-only; extensions never read it.
type ToolPlan struct {
	Tool        api.AIToolRecord
	Args        json.RawMessage
	Description string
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

// userApprovedKey marks a request the user already allowed.
type userApprovedKey struct{}

// WithUserApproval marks ctx as serving a call the user allowed, such as a destructive AI tool call. The services of
// that request do not ask again. Only the host sets it, on the context of the request it sends.
func WithUserApproval(ctx context.Context) context.Context {
	return context.WithValue(ctx, userApprovedKey{}, true)
}

// UserApproved reports whether WithUserApproval marked ctx.
func UserApproved(ctx context.Context) bool {
	approved, _ := ctx.Value(userApprovedKey{}).(bool)
	return approved
}

// Question is the approval question of the call: the extension and, in its words, what the call will do. A tool that
// describes nothing is named with the whole of its arguments: the host's compact row clips the question, and the full
// request shows all of it.
func (p ToolPlan) Question() string {
	what := p.Description
	if what == "" {
		what = fmt.Sprintf("Run “%s” with %s", p.Tool.Name, p.Args)
	}
	return p.Tool.ExtensionTitle + ": " + what
}

// ExtensionToolError is a failure an extension's own code returned for a tool call, such as describing it. Its text is
// the extension's: the host shows it to the user and never to the model.
type ExtensionToolError struct{ Err error }

func (e ExtensionToolError) Error() string { return e.Err.Error() }

func (e ExtensionToolError) Unwrap() error { return e.Err }
