package chat

import "github.com/pablopunk/nvm/native/internal/ai/agent"

// setupFor is the loop setup of a chat: its model tier and, for conversations, the tools and the launch grant of the
// message the user typed for this turn.
func (s *Service) setupFor(chat Chat, typed typedMessage) (agent.Setup, *BuilderTurn) {
	var builderTurn *BuilderTurn
	setup := agent.Setup{
		Model: &routeModel{
			client:    s.opts.Client,
			tier:      chat.Tier,
			dispatch:  s.opts.Dispatch,
			note:      s.noteRoute,
			preflight: s.opts.Preflight,
		},
		Clock: s.opts.Clock,
	}
	switch {
	case chat.Kind == KindConversation:
		setup.Tools = s.opts.Tools.Registry
		setup.Policy = s.opts.Tools.Policy
		setup.Waiver = typedMessageWaiver(s.opts.Tools, typed)
	case chat.Kind == KindBuilder && s.opts.BuilderTools != nil:
		tools := s.opts.BuilderTools(chat.ID)
		builderTurn = tools.BuilderTurn
		setup.Tools = tools.Registry
		setup.Policy = tools.Policy
		setup.MaxSteps = BuilderMaxSteps
		setup.ToolTimeout = BuilderToolTimeout
	}
	return setup, builderTurn
}

// typedMessageWaiver is the toolset's waiver for the message the user typed for this turn. A turn without one, such as
// Ask Again, a retry in a new chat or a message an extension sent, gets no waiver, so every launch asks.
func typedMessageWaiver(tools Toolset, typed typedMessage) agent.Waiver {
	if tools.Waiver == nil || typed == "" {
		return nil
	}
	return tools.Waiver(string(typed))
}
