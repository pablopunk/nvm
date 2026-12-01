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
	var hostIDs map[string]string
	for i := range messages {
		message := &messages[i]
		switch {
		case message.Author == AuthorAssistant && len(message.Calls) > 0:
			hostIDs = nil
			if message.Private {
				hostIDs = map[string]string{}
				message.Calls = hostCalls(i, message.Calls, ranAs[i], hostIDs)
			}
		case message.Author == AuthorTool && message.Tool != nil && hostIDs != nil:
			run := *message.Tool
			run.CallID = hostCallID(hostIDs, run.CallID)
			run.ParentID = hostCallID(hostIDs, run.ParentID)
			message.Tool = &run
		}
	}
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
func hostCalls(message int, calls []backend.ToolCall, ranAs map[string]string, hostIDs map[string]string) []backend.ToolCall {
	out := make([]backend.ToolCall, len(calls))
	for j, call := range calls {
		if ranAs[call.ID] != call.Function.Name {
			call.Function.Name = agent.UnknownToolName
		}
		hostIDs[call.ID] = privateCallID(message, j)
		call.ID = hostIDs[call.ID]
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
func hostCallID(hostIDs map[string]string, id string) string {
	if host, ok := hostIDs[id]; ok {
		return host
	}
	if cut := strings.LastIndex(id, ":"); cut > 0 {
		if host, ok := hostIDs[id[:cut]]; ok {
			return host + id[cut:]
		}
	}
	return id
}
