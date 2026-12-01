package chat

import (
	"fmt"
	"strings"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/backend"
)

// withHostCallMetadata gives each private assistant message's calls, in place, the host's correlation IDs and the
// catalog's tool names, and moves the tool rows that answer them, nested steps included, to the new IDs. The model
// writes a call's ID and name, so after it read private data either one can carry that data; a call to a tool outside
// the catalog keeps agent.UnknownToolName. A public message's calls keep their IDs, which its rows still match.
func withHostCallMetadata(messages []Message) {
	ranAs := toolNamesOfCalls(messages)
	var hostIDs *privateReplyCallIDs
	for i := range messages {
		message := &messages[i]
		switch {
		case message.Author == AuthorAssistant && len(message.Calls) > 0:
			hostIDs = nil
			if message.Private {
				hostIDs = newPrivateReplyCallIDs()
				message.Calls = hostCalls(i, message.Calls, ranAs[i], hostIDs)
			}
		case message.Author == AuthorTool && message.Tool != nil && hostIDs != nil:
			run := *message.Tool
			hostIDs.moveRow(&run)
			message.Tool = &run
		}
	}
}

// privateReplyCallIDs maps the model's call IDs of one private reply to the host's, by occurrence: the n-th row of a
// call ID the model repeated answers the n-th call with that ID, and nested steps follow the row they run under.
type privateReplyCallIDs struct {
	unanswered map[string][]string
	answered   map[string]string
}

func newPrivateReplyCallIDs() *privateReplyCallIDs {
	return &privateReplyCallIDs{unanswered: map[string][]string{}, answered: map[string]string{}}
}

func (p *privateReplyCallIDs) add(modelID, hostID string) {
	p.unanswered[modelID] = append(p.unanswered[modelID], hostID)
}

// moveRow gives a row of the reply the host's IDs: a call's row takes its call's, and a nested step its parent row's.
func (p *privateReplyCallIDs) moveRow(run *ToolRun) {
	if run.ParentID == "" {
		run.CallID = p.answer(run.CallID)
		return
	}
	run.ParentID = hostCallID(p.latest, run.ParentID)
	run.CallID = hostCallID(p.latest, run.CallID)
}

func (p *privateReplyCallIDs) answer(modelID string) string {
	if pending := p.unanswered[modelID]; len(pending) > 0 {
		p.answered[modelID], p.unanswered[modelID] = pending[0], pending[1:]
	}
	return hostCallID(p.latest, modelID)
}

// latest is the host's ID of the last call with modelID that a row answered, or of its first call while none has.
func (p *privateReplyCallIDs) latest(modelID string) (string, bool) {
	if host, ok := p.answered[modelID]; ok {
		return host, true
	}
	if pending := p.unanswered[modelID]; len(pending) > 0 {
		return pending[0], true
	}
	return "", false
}

// toolNamesOfCalls maps each assistant message with calls, by index, to the tool name its rows ran each call as. The
// agent names a row after a catalog tool, or agent.UnknownToolName.
func toolNamesOfCalls(messages []Message) map[int]map[string]string {
	names := map[int]map[string]string{}
	owner := -1
	for i, message := range messages {
		switch {
		case message.Author == AuthorAssistant && len(message.Calls) > 0:
			owner = i
			names[owner] = map[string]string{}
		case message.Author == AuthorTool && message.Tool != nil && owner >= 0:
			names[owner][message.Tool.CallID] = message.Tool.Name
		}
	}
	return names
}

// hostCalls is calls with the host's IDs, recorded in hostIDs by the model's, and each name its row ran it as.
func hostCalls(message int, calls []backend.ToolCall, ranAs map[string]string, hostIDs *privateReplyCallIDs) []backend.ToolCall {
	out := make([]backend.ToolCall, len(calls))
	for j, call := range calls {
		if ranAs[call.ID] != call.Function.Name {
			call.Function.Name = agent.UnknownToolName
		}
		hostID := privateCallID(message, j)
		hostIDs.add(call.ID, hostID)
		call.ID = hostID
		out[j] = call
	}
	return out
}

// privateCallID is the host's correlation ID of the n-th call of the private assistant message at index message.
func privateCallID(message, n int) string {
	return fmt.Sprintf("private-call-%d-%d", message, n)
}

// hostCallID is the host's ID of a row's call: of the call itself, or of the call its nested step ID ("<call>:<n>")
// names. An ID the private message did not make stays.
func hostCallID(hostIDOf func(string) (string, bool), id string) string {
	if host, ok := hostIDOf(id); ok {
		return host
	}
	if cut := strings.LastIndex(id, ":"); cut > 0 {
		if host, ok := hostIDOf(id[:cut]); ok {
			return host + id[cut:]
		}
	}
	return id
}
