package chat

import (
	"fmt"

	"github.com/pablopunk/nvm/native/internal/backend"
)

// callAnswer is the row that answered one call of a reply: whether a row claimed the call, and the text the model reads
// once that row has ended.
type callAnswer struct {
	claimed  bool
	finished bool
	text     string
}

// answersByReply maps each assistant message, by index, to the answer of each of its calls, by position. A tool row
// belongs to the latest assistant message before it and answers the first call of that message with its ID that no
// earlier row answered, so a model that repeats an ID, such as call_0 on every step, still pairs each call with its row.
func answersByReply(messages []Message) map[int][]callAnswer {
	answers := map[int][]callAnswer{}
	owner := -1
	for i, message := range messages {
		switch {
		case message.Author == AuthorAssistant:
			owner = i
			answers[i] = make([]callAnswer, len(message.Calls))
		case isTopLevelToolRow(message) && owner >= 0:
			claimFirstUnansweredCall(messages[owner].Calls, answers[owner], message)
		}
	}
	return answers
}

// isTopLevelToolRow reports whether message is the row of a call the model made, not a nested step of one.
func isTopLevelToolRow(message Message) bool {
	return message.Author == AuthorTool && message.Tool != nil && message.Tool.ParentID == ""
}

func claimFirstUnansweredCall(calls []backend.ToolCall, answers []callAnswer, row Message) {
	for j, call := range calls {
		if call.ID == row.Tool.CallID && !answers[j].claimed {
			answers[j] = callAnswer{claimed: true, finished: !toolStillRunning(row.Status), text: row.Text}
			return
		}
	}
}

// wireCallIDs hands each replayed call an ID no other call of the request has: the model's own the first time it
// appears, and a numbered variant of it after that.
type wireCallIDs struct {
	modelIDs map[string]bool
	taken    map[string]bool
}

func newWireCallIDs(messages []Message) *wireCallIDs {
	ids := &wireCallIDs{modelIDs: map[string]bool{}, taken: map[string]bool{}}
	for _, message := range messages {
		for _, call := range message.Calls {
			ids.modelIDs[call.ID] = true
		}
	}
	return ids
}

func (w *wireCallIDs) next(modelID string) string {
	id := modelID
	for n := 2; w.taken[id]; n++ {
		if candidate := fmt.Sprintf("%s-%d", modelID, n); !w.modelIDs[candidate] {
			id = candidate
		}
	}
	w.taken[id] = true
	return id
}
