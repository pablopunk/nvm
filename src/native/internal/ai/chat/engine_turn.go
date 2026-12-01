package chat

import (
	"context"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/backend"
)

// engineOf is the engine that drives the chat's replies, or nil for the native loop.
func (s *Service) engineOf(chat Chat) agent.Engine {
	if s.opts.Engine == nil {
		return nil
	}
	return s.opts.Engine(chat)
}

// historyFor is what engine reads of the chat: the conversation's text for an engine that keeps no tool traffic, and
// the whole wire request, tool calls and answers included, for the native loop.
func (s *Service) historyFor(engine agent.Engine, chat Chat) []backend.Message {
	if engine != nil {
		return ConversationText(s.opts.SystemPrompt(chat), chat)
	}
	return Request(s.opts.SystemPrompt(chat), chat)
}

// startAgent begins the turn: on engine when there is one, on the native loop otherwise.
func (s *Service) startAgent(engine agent.Engine, history []backend.Message, setup agent.Setup) *agent.Turn {
	if engine != nil {
		return agent.StartExternal(context.Background(), setup, engine, history)
	}
	return agent.Start(context.Background(), setup, history)
}
