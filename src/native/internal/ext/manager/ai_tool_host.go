package manager

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// AIToolSource is what the AI tool host reads and runs. *Manager implements it.
type AIToolSource interface {
	// DeclaredAITools lists the tools of the runnable extensions as the host enforces them, with the load each belongs to.
	DeclaredAITools() []api.AIToolRecord
	// DispatchAITool runs a planned call on the load it was planned against, and refuses it unrun when that load, its
	// source revision or the tool's class changed since.
	DispatchAITool(ctx context.Context, plan protocol.ToolPlan) (json.RawMessage, error)
}

var errAIToolsUnavailable = fmt.Errorf("extension AI tools cannot be used before the extensions start: %w", api.ErrNotAvailable)

// AIToolHost lists, plans and dispatches the AI tools of enabled extensions, as services.AIToolHost says. A plan holds
// the arguments in their one normalized form, checked against the tool's input; dispatch runs that same plan and no
// other.
type AIToolHost struct {
	source func() AIToolSource
}

// NewAIToolHost returns the host over source, which returns nil until the extensions start.
func NewAIToolHost(source func() AIToolSource) AIToolHost {
	return AIToolHost{source: source}
}

// List returns the tools that match every word of query.
func (h AIToolHost) List(query string) []api.AIToolRecord {
	source := h.source()
	if source == nil {
		return nil
	}
	words := strings.Fields(strings.ToLower(query))
	var out []api.AIToolRecord
	for _, tool := range source.DeclaredAITools() {
		text := strings.ToLower(strings.Join([]string{tool.ExtensionID, tool.ExtensionTitle, tool.Name, tool.Description}, " "))
		if holdsEveryWord(text, words) {
			out = append(out, tool)
		}
	}
	return out
}

// Plan finds the tool among the enabled extensions' tools, normalizes args once and checks that form against the
// tool's input, from host data alone: no extension code runs and the extension does not see the arguments before the
// user allows the call.
func (h AIToolHost) Plan(extensionID, tool string, args json.RawMessage) (protocol.ToolPlan, error) {
	source := h.source()
	if source == nil {
		return protocol.ToolPlan{Tool: api.AIToolRecord{ExtensionID: extensionID, Name: tool}, Args: args}, errAIToolsUnavailable
	}
	record, found := findAITool(source.DeclaredAITools(), extensionID, tool)
	if !found {
		return protocol.ToolPlan{Tool: record, Args: args}, fmt.Errorf("no enabled extension %q has the tool %q; list the tools first: %w", extensionID, tool, api.ErrInvalidInput)
	}
	normalized, err := checkAIToolArgs(record.InputSchema, args)
	return protocol.ToolPlan{Tool: record, Args: normalized}, err
}

// Dispatch runs plan. A plan whose class asks the user runs only by redeeming grant, the user's one-shot approval of
// exactly this plan; anything else is refused unrun. The outcome is private when the tool's results are, or when the
// tool's nested service calls read private data. A nested dispatch shares its caller's record, and is refused unrun
// once that record holds a private read. The outcome's mark holds on failure as well, whose words may quote the data.
// The tool's nested service work ends with ctx.
func (h AIToolHost) Dispatch(ctx context.Context, plan protocol.ToolPlan, grant *protocol.EffectGrant) (protocol.ToolOutcome, error) {
	source := h.source()
	if source == nil {
		return protocol.ToolOutcome{}, errAIToolsUnavailable
	}
	if protocol.AIToolNeedsGrant(plan.Tool.Class) {
		if err := grant.Redeem(plan.EffectBinding()); err != nil {
			return protocol.ToolOutcome{}, err
		}
	}
	ctx, reads := sharedPrivateReads(ctx)
	if reads.Read() {
		return protocol.ToolOutcome{}, errExtensionCodeAfterPrivateRead
	}
	data, err := source.DispatchAITool(protocol.WithCallerScope(ctx), plan)
	outcome := protocol.ToolOutcome{Data: data, Private: plan.Tool.Private || reads.Read()}
	if outcome.Private {
		protocol.MarkPrivateRead(ctx)
	}
	return outcome, err
}

// errExtensionCodeAfterPrivateRead refuses, unrun, a dispatch nested under work that already read private data.
var errExtensionCodeAfterPrivateRead = fmt.Errorf("extension tools are unavailable after reading private data in this turn: %w", api.ErrPermission)

// sharedPrivateReads is ctx with the private-read record of the dispatch: its caller's when it is nested, so one read
// below the outermost dispatch marks them all at once, or a new one.
func sharedPrivateReads(ctx context.Context) (context.Context, *protocol.PrivateReads) {
	if reads := protocol.PrivateReadsOf(ctx); reads != nil {
		return ctx, reads
	}
	reads := &protocol.PrivateReads{}
	return protocol.WithPrivateReads(ctx, reads), reads
}

func findAITool(tools []api.AIToolRecord, extensionID, name string) (api.AIToolRecord, bool) {
	for _, tool := range tools {
		if tool.ExtensionID == extensionID && tool.Name == name {
			return tool, true
		}
	}
	return api.AIToolRecord{ExtensionID: extensionID, Name: name}, false
}
