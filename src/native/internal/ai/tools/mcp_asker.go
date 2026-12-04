package tools

import (
	"context"
	"errors"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

const (
	mcpQuestionLabel    = "Allow an MCP tool call"
	maxMCPToolNameRunes = 64
)

var errMCPNoApprovalRow = errors.New("this MCP call cannot be asked about here")

// ToolServerAsker answers the MCP servers host's questions in the chat's approval row: each question is a step nested
// under the call_mcp_tool call whose Invoke asked it, so the chat shows one kind of question. Besides Allow it offers the
// lasting answers the host's decision allows ("Allow for This Chat", "Always Allow"); a disclosure question offers
// none. Outside a chat turn nothing can answer, and the call is refused.
type ToolServerAsker struct{}

// Ask shows the question and waits for the user.
func (ToolServerAsker) Ask(ctx context.Context, question toolservers.Question) (toolservers.Answer, error) {
	steps := agent.SubCallsFrom(ctx)
	if steps == nil {
		return toolservers.Answer{}, errMCPNoApprovalRow
	}
	step := steps.Begin(mcpQuestionLabel, mcpQuestionDetail(question))
	answer, err := askWithScopes(ctx, step, answerScopesOf(question.Decision))
	switch {
	case err != nil:
		step.End(agent.CallCancelled, "Stopped before it ran", "The question ended before the user answered.")
		return toolservers.Answer{}, err
	case !answer.Allowed:
		step.End(agent.CallRefused, "Refused by you", "The user did not allow this MCP tool call.")
		return toolservers.Answer{}, nil
	}
	outcome := allowedOutcomes[answer.Scope]
	step.End(agent.CallRan, outcome, "The user allowed this MCP tool call: "+outcome+".")
	return toolservers.Answer{Allowed: true, Scope: grantScopes[answer.Scope]}, nil
}

// allowedOutcomes are the transcript lines of each answer that allows.
var allowedOutcomes = map[agent.AnswerScope]string{"": "Allowed once", agent.AnswerForChat: "Allowed for this chat", agent.AnswerAlways: "Always allowed"}

// grantScopes are the host grants each lasting answer stores.
var grantScopes = map[agent.AnswerScope]toolservers.GrantScope{agent.AnswerForChat: toolservers.GrantForChat, agent.AnswerAlways: toolservers.GrantAlways}

// answerScopesOf are the lasting answers the host's decision lets the question offer.
func answerScopesOf(decision toolservers.Decision) []agent.AnswerScope {
	var scopes []agent.AnswerScope
	for _, scope := range decision.Scopes {
		for answer, grant := range grantScopes {
			if grant == scope {
				scopes = append(scopes, answer)
			}
		}
	}
	return scopes
}

// askWithScopes asks with the lasting answers when the step can offer them, and allows once otherwise.
func askWithScopes(ctx context.Context, step agent.SubCall, scopes []agent.AnswerScope) (agent.Answer, error) {
	if scoped, ok := step.(agent.ScopedSubCall); ok && len(scopes) > 0 {
		return scoped.AskScoped(ctx, scopes)
	}
	allowed, err := step.Ask(ctx)
	return agent.Answer{Allowed: allowed}, err
}

// mcpQuestionDetail is the question: its first line from host data (the server's id and the tool's name as the host
// listed and scrubbed it), then exactly the arguments the call sends, as validated, every hidden character written out,
// so Show Full Request on the row shows the whole payload. In a turn that read private data it opens with the
// disclosure label.
func mcpQuestionDetail(question toolservers.Question) string {
	detail := fmt.Sprintf("Run “%s” from the MCP server %s", agent.VisiblePayload(clip(question.Tool.Name, maxMCPToolNameRunes)), agent.VisiblePayload(question.ServerID))
	if len(question.Arguments) > 0 {
		detail += "\n" + agent.VisiblePayload(agent.CanonicalArguments(question.Arguments))
	}
	if question.Decision.Outcome == toolservers.OutcomeAskDisclosure {
		return agent.PrivateTurnDisclosure + detail
	}
	return detail
}
