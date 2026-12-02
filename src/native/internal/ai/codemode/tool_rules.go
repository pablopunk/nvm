package codemode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/ext/protocol"
)

// toolRules are the operations of the tools service a program may use. Listing reads only the declarations. A call has
// the class the host enforces for the tool, from its extension's declaration and floor, so the question and how often it
// is asked follow the tool, never the program. A call the host cannot plan is refused before anyone is asked, and the
// class it falls back to asks every time.
func toolRules() map[key]rule {
	op := func(name string) key { return key{protocol.ServiceTools, name} }
	return map[key]rule{
		op(protocol.OpList): {class: ClassRead, label: "Listing extension tools", describe: describeToolQuery, journal: journalNone},
		op(protocol.OpCall): {class: ClassDestructive, label: "Using an extension tool", prepare: prepareToolCall,
			classify: classifyToolCall, describe: describeToolCall, subject: toolCallSubject, journal: journalToolCall,
			runsExtensionCode: true, startsExtensionCode: always, dispatch: dispatchPlannedToolCall},
	}
}

var errToolsUnavailable = errors.New("extension tools are not available in this build")

// prepareToolCall has the host find the tool among the enabled extensions and check the arguments against its input,
// from host data alone: no extension code runs before the user allows the call. The call runs with the arguments as the
// host checked them.
func prepareToolCall(g *gate, call protocol.ServiceCall) (protocol.ServiceCall, error) {
	var args protocol.ToolCallArgs
	_ = json.Unmarshal(call.Args, &args)
	unplanned := protocol.ToolPlan{Tool: api.AIToolRecord{ExtensionID: args.ExtensionID, Name: args.Tool}, Args: args.Args}
	if g.tools == nil {
		keepPlan(g, unplanned)
		return call, errToolsUnavailable
	}
	plan, err := g.tools.Plan(args.ExtensionID, args.Tool, args.Args)
	if plan.Tool.Name == "" {
		plan = unplanned
	}
	keepPlan(g, plan)
	if err != nil {
		return call, err
	}
	args.Args = plan.Args
	checked, _ := json.Marshal(args)
	call.Args = checked
	return call, nil
}

// dispatchPlannedToolCall runs the plan the user was asked about, on the grant of that plan when its class asks: the
// gate reaches it only once the call may run. The run's result turns private when the tool's outcome is private, its
// failure included.
func dispatchPlannedToolCall(g *gate, ctx context.Context, _ protocol.ServiceCall) protocol.ServiceReply {
	plan := keptPlan[protocol.ToolPlan](g)
	var grant *protocol.EffectGrant
	if protocol.AIToolNeedsGrant(plan.Tool.Class) {
		grant = protocol.MintEffectGrant(plan.EffectBinding())
	}
	outcome, err := g.tools.Dispatch(ctx, plan, grant)
	if outcome.Private {
		g.noteAPrivateRead()
	}
	if err != nil {
		failure := failureOfError(err)
		return protocol.ServiceReply{Failure: &failure}
	}
	return protocol.ServiceReply{Data: outcome.Data}
}

// failureOfError is the failure an error stands for, keeping the code of a failure an extension returned.
func failureOfError(err error) api.Failure {
	var returned protocol.FailureError
	if errors.As(err, &returned) {
		return returned.Failure
	}
	return api.FailureOf(err)
}

// classifyToolCall is the class the host enforces for the planned tool. The scope names the tool's extension; with the
// call's canonical arguments it is one answer's reach, so a sensitive read asks once per exact call in the turn and an
// external, destructive or setting call asks every time.
func classifyToolCall(g *gate) (Class, string) {
	tool := keptPlan[protocol.ToolPlan](g).Tool
	return Class(tool.Class), protocol.ServiceTools + "/" + tool.ExtensionID
}

func describeToolQuery(_ *gate, call protocol.ServiceCall) string {
	var args protocol.QueryArgs
	_ = json.Unmarshal(call.Args, &args)
	if args.Query == "" {
		return "Every extension's tools"
	}
	return fmt.Sprintf("Tools matching “%s”", clip(args.Query, 60))
}

// describeToolCall is the question of a tool call, which the host writes: the extension's title, the tool's name and
// every argument whole, with every hidden character written out, titles included, so what the user reads is what the
// call acts on.
func describeToolCall(g *gate, _ protocol.ServiceCall) string {
	plan := keptPlan[protocol.ToolPlan](g)
	if plan.Tool.ExtensionTitle == "" {
		return agent.VisiblePayload(fmt.Sprintf("Use tool %s of %s, which no enabled extension has", clip(plan.Tool.Name, 40), clip(plan.Tool.ExtensionID, 40)))
	}
	return agent.VisiblePayload(plan.Question())
}

// toolCallSubject names a tool call for the model by its tool and extension only. The arguments can hold private data
// the call acts on, so they stay in the user's question.
func toolCallSubject(g *gate, _ protocol.ServiceCall) string {
	return "Use " + toolAndExtensionName(keptPlan[protocol.ToolPlan](g).Tool)
}

func toolAndExtensionName(tool api.AIToolRecord) string {
	extension := tool.ExtensionTitle
	if extension == "" {
		extension = tool.ExtensionID
	}
	return fmt.Sprintf("“%s” of %s", clip(tool.Name, 40), clip(extension, 40))
}

func journalToolCall(g *gate, _ protocol.ServiceCall, _ protocol.ServiceReply) string {
	plan := keptPlan[protocol.ToolPlan](g)
	line := "used " + toolAndExtensionName(plan.Tool)
	if Class(plan.Tool.Class).asksEachTime() {
		line += " (the user allowed it)"
	}
	return line
}
