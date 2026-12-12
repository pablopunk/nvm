package aichats

import (
	"github.com/pablopunk/nvm/native/internal/ext/api"
	"github.com/pablopunk/nvm/native/internal/search"
)

// Capabilities the ask-about commands need, by the names ctx.System().HasCapability answers to.
const (
	capAskSelection = "ask-ai.selection"
	capAskScreen    = "ask-ai.screen"
)

// askAboutCommands lists the commands that open a chat about what the user looks at. A command that asks for what this
// computer cannot read is not listed, so the palette never offers one that cannot run; where both can be read, one
// command asks for both.
func askAboutCommands(ctx api.Context) []api.Command {
	selection := ctx.System().HasCapability(capAskSelection)
	screen := ctx.System().HasCapability(capAskScreen)
	var commands []api.Command
	if selection && screen {
		commands = append(commands, askAboutCommand(CommandAskAboutThis, "Ask AI About This", "Attach the selected text and a picture of the window"))
	}
	if selection {
		commands = append(commands, askAboutCommand(CommandAskAboutSelection, "Ask AI About Selection", "Attach the selected text, then type your question"))
	}
	if screen {
		commands = append(commands, askAboutCommand(CommandAskAboutScreen, "Ask AI About Screen", "Attach a picture of the window, then type your question"))
	}
	return commands
}

// askAboutCommand is one of the ask-about commands. Its action keeps the palette open: the chat opens over it once the
// capture is done.
func askAboutCommand(id, title, subtitle string) api.Command {
	return api.Command{
		ID: id, Title: title, Subtitle: subtitle, Icon: "sparkles", Score: scoreAIChatsCommand,
		Section: search.KindCommands, LearnKey: "cmd:" + title, Placement: []api.Placement{api.PlacementSearch},
		Keywords:   []string{"ask ai about this selection screen window context attach question look"},
		Appearance: &api.Appearance{Foreground: "purple"},
	}
}

// askAboutAction opens a new chat with what the user looks at captured and attached by the host, ready for the question.
func askAboutAction(selection, screen bool) api.Action {
	return api.Action{Kind: api.ActionChat, Op: api.ChatNew, Chat: &api.ChatAction{
		Context: &api.ChatContext{Selection: selection, Screen: screen},
	}}
}
