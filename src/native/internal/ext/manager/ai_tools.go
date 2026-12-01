package manager

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// errAIToolPlanStale refuses a planned call whose extension was reloaded, changed source or changed the tool's class
// after the plan was made: the user's answer was about the plan, not about what runs now.
var errAIToolPlanStale = fmt.Errorf("the extension changed after the call was planned, so it did not run; plan and ask again: %w", api.ErrPermission)

// DeclaredAITools lists the AI tools of every runnable extension, sorted by folder, each with the class the host
// enforces, the load it belongs to and whether its results are private. A disabled extension declares none.
func (m *Manager) DeclaredAITools() []api.AIToolRecord {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []api.AIToolRecord
	for _, key := range m.sortedKeysLocked() {
		e := m.entries[key]
		if e.runtime == nil || !m.isRunnable(e) {
			continue
		}
		for _, tool := range e.bundle.Manifest.AITools {
			out = append(out, aiToolRecordOf(e, tool))
		}
	}
	return out
}

func aiToolRecordOf(e *entry, tool api.AITool) api.AIToolRecord {
	manifest := e.bundle.Manifest
	return api.AIToolRecord{ExtensionID: manifest.ID, ExtensionTitle: manifest.Title, Name: tool.Name,
		Description: tool.Description, InputSchema: tool.InputSchema, Class: manifest.EnforcedAIToolClass(tool),
		Revision: e.bundle.Hash, Generation: e.generation, Private: manifest.AIToolResultsArePrivate()}
}

// DispatchAITool runs the call of plan on the runtime of the load the plan was made against. It captures that runtime
// under the same lock that checks the load, the source revision and the tool's class, and refuses unrun when any of
// them changed since the plan.
func (m *Manager) DispatchAITool(ctx context.Context, plan protocol.ToolPlan) (json.RawMessage, error) {
	runtime, err := m.runtimeOfPlan(plan.Tool)
	if err != nil {
		return nil, err
	}
	var result json.RawMessage
	call := api.AIToolCall{Name: plan.Tool.Name, Args: plan.Args}
	failure, err := m.callRuntime(ctx, runtime, plan.Tool.ExtensionID, protocol.MethodAITool, protocol.AIToolInvocation(call), &result)
	return result, toolError(failure, err)
}

func (m *Manager) runtimeOfPlan(planned api.AIToolRecord) (runner, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, err := m.findLocked(planned.ExtensionID)
	if err != nil || e.runtime == nil || !m.isRunnable(e) || !m.supportedHere(e) {
		return nil, ErrUnknownExtension
	}
	if e.generation != planned.Generation || e.bundle.Hash != planned.Revision {
		return nil, errAIToolPlanStale
	}
	for _, tool := range e.bundle.Manifest.AITools {
		if tool.Name == planned.Name && aiToolRecordOf(e, tool).Class == planned.Class {
			return e.runtime, nil
		}
	}
	return nil, errAIToolPlanStale
}

func toolError(failure *api.Failure, err error) error {
	if err != nil {
		return err
	}
	return protocol.ErrorOf(failure)
}
