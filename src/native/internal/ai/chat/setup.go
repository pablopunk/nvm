package chat

import (
	"log"
	"slices"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
)

// setupFor is the loop setup of a chat: its model tier and, for conversations, the tools. A conversation has the
// app's tools and the extension tools together, so any conversation can write an extension and becomes bound to it.
func (s *Service) setupFor(chat Chat) (agent.Setup, *BuilderTurn) {
	setup := agent.Setup{
		Model: &routeModel{
			client:    s.opts.Client,
			tier:      chat.Tier,
			dispatch:  s.opts.Dispatch,
			note:      s.noteRoute,
			preflight: s.opts.Preflight,
		},
		Clock:        s.opts.Clock,
		SeesPictures: s.modelSeesPictures(chat.Tier),
	}
	if chat.Kind != KindConversation {
		return setup, nil
	}
	setup.Policy = s.opts.Tools.Policy
	setup.MaxSteps = ConversationMaxSteps
	if s.opts.BuilderTools == nil {
		setup.Tools = s.opts.Tools.Registry
		return setup, nil
	}
	extension := s.opts.BuilderTools(chat.ID)
	tools, err := MergeTools(s.opts.Tools.Registry, extension.Registry)
	if err != nil {
		log.Println("chat: could not add the extension tools:", err)
		setup.Tools = s.opts.Tools.Registry
		return setup, nil
	}
	setup.Tools = tools
	return setup, extension.BuilderTurn
}

// MergeTools is one registry of the tools of every registry given, in order. A nil registry adds nothing.
func MergeTools(registries ...*agent.Registry) (*agent.Registry, error) {
	var all []agent.Tool
	for _, registry := range registries {
		if registry != nil {
			all = append(all, registry.All()...)
		}
	}
	return agent.NewRegistry(all...)
}

// modelSeesPictures reports whether the route of tier takes images, as the backend last described it. A route not yet
// described takes text only, so a tool's pictures never reach a model that cannot read them.
func (s *Service) modelSeesPictures(tier Tier) bool {
	return slices.Contains(s.models[tier].Input, "image")
}
