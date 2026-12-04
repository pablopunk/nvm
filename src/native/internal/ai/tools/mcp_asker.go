package tools

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/features/toolservers"
)

const (
	mcpQuestionLabel    = "Allow an MCP tool call"
	maxMCPToolNameRunes = 64
	// maxNamedDisclosedServers bounds the servers a disclosure question names; it counts the rest.
	maxNamedDisclosedServers = 3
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
	step := steps.Begin(mcpQuestionLabel, mcpQuestionDetail(question, agent.PrivateDataFrom(ctx)))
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
// disclosure label, which names the other servers the data came from when they are its only sources.
func mcpQuestionDetail(question toolservers.Question, private *agent.PrivateData) string {
	detail := fmt.Sprintf("Run “%s” from the MCP server %s", agent.VisiblePayload(clip(question.Tool.Name, maxMCPToolNameRunes)), agent.VisiblePayload(question.ServerID))
	if len(question.Arguments) > 0 {
		detail += "\n" + agent.VisiblePayload(agent.CanonicalArguments(question.Arguments))
	}
	if question.Decision.Outcome == toolservers.OutcomeAskDisclosure {
		return mcpDisclosureLabel(private, question.ServerID) + detail
	}
	return detail
}

// mcpDisclosureLabel says what a call to serverID can disclose: what the turn read from the other MCP servers it
// names, or, when the turn read anything else, any private data.
func mcpDisclosureLabel(private *agent.PrivateData, serverID string) string {
	servers, onlyFromServers := otherMCPServersRead(private, serverID)
	if !onlyFromServers || len(servers) == 0 {
		return agent.PrivateTurnDisclosure
	}
	noun := "the MCP server "
	if len(servers) > 1 {
		noun = "the MCP servers "
	}
	return "Discloses what this chat read from " + noun + namedServers(servers) + ": "
}

// otherMCPServersRead lists the ids of the MCP servers other than serverID the turn read private data from, and
// reports whether those servers and serverID's own source are all it read from. A second source of serverID, such as
// its replaced program, has no other id to name, so it counts as something else.
func otherMCPServersRead(private *agent.PrivateData, serverID string) (servers []string, onlyFromServers bool) {
	sources, unsourced := private.Sources()
	onlyFromServers = !unsourced
	sourcesOfServer := 0
	for _, source := range sources {
		id, isMCP := toolservers.ServerOfSource(source)
		switch {
		case !isMCP:
			onlyFromServers = false
		case id == serverID:
			sourcesOfServer++
		case !slices.Contains(servers, id):
			servers = append(servers, id)
		}
	}
	return servers, onlyFromServers && sourcesOfServer <= 1
}

// namedServers writes up to maxNamedDisclosedServers ids, each as the row shows host data, and counts the rest.
func namedServers(servers []string) string {
	named := make([]string, 0, maxNamedDisclosedServers)
	for _, id := range servers[:min(len(servers), maxNamedDisclosedServers)] {
		named = append(named, agent.VisiblePayload(id))
	}
	text := strings.Join(named, ", ")
	if more := len(servers) - len(named); more > 0 {
		text += fmt.Sprintf(" and %d more", more)
	}
	return text
}
