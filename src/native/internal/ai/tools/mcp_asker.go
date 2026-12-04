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
// under the call_mcp_tool call whose Invoke asked it, so the chat shows one kind of question. It offers "Allow once"
// only; a turn that read private data gets the one-shot disclosure question. Outside a chat turn nothing can answer,
// and the call is refused.
type ToolServerAsker struct{}

// Ask shows the question and waits for the user.
func (ToolServerAsker) Ask(ctx context.Context, question toolservers.Question) (toolservers.Answer, error) {
	steps := agent.SubCallsFrom(ctx)
	if steps == nil {
		return toolservers.Answer{}, errMCPNoApprovalRow
	}
	step := steps.Begin(mcpQuestionLabel, mcpQuestionDetail(question))
	allowed, err := step.Ask(ctx)
	switch {
	case err != nil:
		step.End(agent.CallCancelled, "Stopped before it ran", "The question ended before the user answered.")
		return toolservers.Answer{}, err
	case !allowed:
		step.End(agent.CallRefused, "Refused by you", "The user did not allow this MCP tool call.")
		return toolservers.Answer{}, nil
	}
	step.End(agent.CallRan, "Allowed once", "The user allowed this MCP tool call once.")
	return toolservers.Answer{Allowed: true}, nil
}

// mcpQuestionDetail is the question, from host data: the server's id and the tool's name as the host listed and
// scrubbed it, every hidden character written out. In a turn that read private data it opens with the disclosure label.
func mcpQuestionDetail(question toolservers.Question) string {
	detail := fmt.Sprintf("Run “%s” from the MCP server %s", agent.VisiblePayload(clip(question.Tool.Name, maxMCPToolNameRunes)), question.ServerID)
	if question.Decision.Outcome == toolservers.OutcomeAskDisclosure {
		return agent.PrivateTurnDisclosure + detail
	}
	return detail
}
