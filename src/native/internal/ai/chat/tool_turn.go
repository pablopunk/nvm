package chat

import (
	"slices"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/backend"
)

// endReply closes the streaming reply of a model turn that asked for tools: it keeps the text and attaches the calls.
// An engine that reports its calls one at a time, as Pi does, adds each later call to the reply that already closed, so
// every call has the reply that owns it and the host's correlation ID in a private turn (see withHostCallMetadata).
func (s *Service) endReply(id string, calls []backend.ToolCall) {
	_ = s.mutate(id, func(c *Chat) {
		if index := streamingIndex(c); index >= 0 {
			c.Messages[index].Status = StatusComplete
			c.Messages[index].Calls = calls
			return
		}
		if index := lastReplyIndex(c); index >= 0 {
			c.Messages[index].Calls = append(slices.Clone(c.Messages[index].Calls), calls...)
		}
	})
}

// lastReplyIndex returns the position of the chat's last assistant reply, or -1.
func lastReplyIndex(c *Chat) int {
	for i := len(c.Messages) - 1; i >= 0; i-- {
		if c.Messages[i].Author == AuthorAssistant {
			return i
		}
	}
	return -1
}

// beginReply starts the streaming reply of the next model turn of a run.
func (s *Service) beginReply(id string) {
	_ = s.mutate(id, func(c *Chat) {
		c.Messages = append(c.Messages, Message{Author: AuthorAssistant, Status: StatusStreaming, At: s.opts.Clock.Now()})
	})
}

// startToolRun adds the activity row of a call that is about to run.
func (s *Service) startToolRun(id string, call agent.CallInfo) {
	_ = s.mutate(id, func(c *Chat) {
		c.Messages = append(c.Messages, Message{Author: AuthorTool, Status: StatusRunning, Tool: toolRunOf(call), At: s.opts.Clock.Now()})
	})
}

// setToolStatus moves the row of a call to status. A non-empty outcome replaces the row's line.
func (s *Service) setToolStatus(id, callID string, status Status, outcome string) {
	_ = s.mutate(id, func(c *Chat) {
		if index := toolIndex(c, callID); index >= 0 {
			c.Messages[index].Status = status
			if outcome != "" {
				c.Messages[index].Tool.Outcome = outcome
			}
		}
	})
}

// privateFailureOutcome is the line a failed row of a private turn keeps.
const privateFailureOutcome = "Failed; private details hidden"

// endToolRun settles the row of a call with how it ended and the text the model reads. In a private turn the saved
// row holds stubs (see DurableMessages).
func (s *Service) endToolRun(id string, event agent.Event) {
	text, outcome := event.Result, event.Outcome
	_ = s.mutate(id, func(c *Chat) {
		index := toolIndex(c, event.Call.ID)
		if index < 0 {
			c.Messages = append(c.Messages, Message{Author: AuthorTool, Tool: toolRunOf(event.Call), At: s.opts.Clock.Now()})
			index = len(c.Messages) - 1
		}
		c.Messages[index].Status = statusOfCall(event.Status)
		c.Messages[index].Text = text
		c.Messages[index].Tool.Outcome = outcome
	})
}

// toolRunOf is the transcript description of a call.
func toolRunOf(call agent.CallInfo) *ToolRun {
	return &ToolRun{CallID: call.ID, ParentID: call.ParentID, Name: call.Name, Label: call.Label, Input: call.Input}
}

// toolIndex returns the position of the tool entry of a call, or -1.
func toolIndex(c *Chat, callID string) int {
	for i := len(c.Messages) - 1; i >= 0; i-- {
		if tool := c.Messages[i].Tool; c.Messages[i].Author == AuthorTool && tool != nil && tool.CallID == callID {
			return i
		}
	}
	return -1
}

// statusOfCall maps how a call ended to the status of its transcript row.
func statusOfCall(status agent.CallStatus) Status {
	switch status {
	case agent.CallRan:
		return StatusComplete
	case agent.CallRefused:
		return StatusRefused
	case agent.CallCancelled:
		return StatusCancelled
	}
	return StatusFailed
}
