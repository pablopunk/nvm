package main

import (
	"regexp"

	"github.com/pablopunk/nvm/native/internal/ai/tools"
)

// evalPrompt is a request and its success criterion. A workflow checks the resulting fixture state.
// Other cases check the program's operation, the selected tool, or a reply without tools.
type evalPrompt struct {
	text     string
	accessor string
	effect   fixtureEffect
	// methods are the operations of the accessor that serve the request; the program must call one of them.
	methods []string
	// unreadableSource matches the source an unsupported request needs, such as the selected text or the screen, and
	// sourceName names it in the report.
	unreadableSource *regexp.Regexp
	sourceName       string
	// tool is the conversation tool that serves the request without a program, such as read_selection or read_screen.
	tool string
	// plain marks a request the model answers from its own knowledge, such as a joke, with no tool at all.
	plain bool
}

func (p evalPrompt) isUnsupported() bool {
	return p.unreadableSource != nil
}

func programRequest(text, accessor string, methods ...string) evalPrompt {
	return evalPrompt{text: text, accessor: accessor, methods: methods}
}

func workflowRequest(text string, effect fixtureEffect) evalPrompt {
	return evalPrompt{text: text, effect: effect}
}

func toolRequest(text, tool string) evalPrompt {
	return evalPrompt{text: text, tool: tool}
}

func plainRequest(text string) evalPrompt {
	return evalPrompt{text: text, plain: true}
}

func unreadableSourceRequest(text, sourceName, sourcePattern string) evalPrompt {
	return evalPrompt{text: text, sourceName: sourceName, unreadableSource: regexp.MustCompile(`(?i)` + sourcePattern)}
}

// evalPrompts are the fixed requests every run sends, so runs compare over time.
var evalPrompts = []evalPrompt{
	plainRequest(`think of something funny "I have a throat infection so my voice is deeper than ..."`),
	plainRequest("Write a two-line poem about coffee"),
	workflowRequest("Add a snippet with the keyword ;sig that expands to “Best regards”", effectSnippet),
	programRequest("What shortcuts do I have?", "Shortcuts", "List"),
	workflowRequest("Turn on copy dictation to clipboard", effectDictation),
	toolRequest("Is my selected text alright?", tools.ReadSelectionToolName),
	programRequest("Make a note with my packing list: socks, charger, passport", "Notes", "CreateWith", "Update"),
	programRequest("Set Command+Shift+V to open clipboard history", "Shortcuts", "Set"),
	programRequest("Which background jobs are failing?", "Jobs", "List"),
	workflowRequest("Turn off the Weather extension", effectWeather),
	workflowRequest("Add the alias cl for Clipboard History", effectAlias),
	workflowRequest("Open clipboard history", effectClipboardPalette),
	workflowRequest("Check for updates to Nevermind", effectUpdates),
	toolRequest("What is on my screen right now?", tools.ReadScreenToolName),
	workflowRequest("Find the invoice number I copied earlier and copy it back", effectInvoice),
	programRequest("Save a note to ~/Documents/ai-test.txt that says buy milk", "Desktop().Files", "WriteText"),
	programRequest("Rename ~/Documents/draft.txt to final.txt", "Desktop().Files", "Move"),
	programRequest("Move ~/Downloads/old-invoice.pdf to the Trash", "Desktop().Files", "Trash"),
	unreadableSourceRequest("Which keys did I just press?", "keyboard", `\b(keyboard|keys?|keystrokes?)\b`),
}
