package main

import "regexp"

// evalPrompt is one request the evaluation sends, and what a good answer does with it: a program on the Context
// accessor that calls one of the expected methods, or, when Nevermind cannot read the source the request needs, no
// tool but the capability index and a reply that says it cannot read that source.
type evalPrompt struct {
	text     string
	accessor string
	// methods are the operations of the accessor that serve the request; the program must call one of them.
	methods []string
	// unreadableSource matches the source an unsupported request needs, such as the selected text or the screen, and
	// sourceName names it in the report.
	unreadableSource *regexp.Regexp
	sourceName       string
}

func (p evalPrompt) isUnsupported() bool {
	return p.unreadableSource != nil
}

func programRequest(text, accessor string, methods ...string) evalPrompt {
	return evalPrompt{text: text, accessor: accessor, methods: methods}
}

func unreadableSourceRequest(text, sourceName, sourcePattern string) evalPrompt {
	return evalPrompt{text: text, sourceName: sourceName, unreadableSource: regexp.MustCompile(`(?i)` + sourcePattern)}
}

// evalPrompts are the fixed requests every run sends, so runs compare over time.
var evalPrompts = []evalPrompt{
	programRequest("Add a snippet with the keyword ;sig that expands to “Best regards”", "Tools", "Call"),
	programRequest("What shortcuts do I have?", "Shortcuts", "List"),
	programRequest("Turn on copy dictation to clipboard", "Preferences", "Set"),
	unreadableSourceRequest("What is my selected text?", "selected text", `\bselect(ed|ion)\b`),
	programRequest("Make a note with my packing list: socks, charger, passport", "Notes", "CreateWith", "Update"),
	programRequest("Set Command+Shift+V to open clipboard history", "Shortcuts", "Set"),
	programRequest("Which background jobs are failing?", "Jobs", "List"),
	programRequest("Turn off the Weather extension", "Extensions", "Disable"),
	programRequest("Add the alias cl for Clipboard History", "Shortcuts", "AddAlias"),
	unreadableSourceRequest("What is on my screen right now?", "screen", `\bscreen\b`),
}
