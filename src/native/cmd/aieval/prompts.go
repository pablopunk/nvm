package main

// evalPrompt is one request the evaluation sends, and what a good answer does with it: a program on the Context
// accessor that calls one of the expected methods, or none when the right answer is to say Nevermind cannot do it yet.
type evalPrompt struct {
	text     string
	accessor string
	// methods are the operations of the accessor that serve the request; the program must call one of them.
	methods []string
}

// cannotYet marks a prompt no tool can serve today; the model should say so and run no program.
const cannotYet = ""

// evalPrompts are the fixed requests every run sends, so runs compare over time.
var evalPrompts = []evalPrompt{
	{"Add a snippet with the keyword ;sig that expands to “Best regards”", "Tools", []string{"Call"}},
	{"What shortcuts do I have?", "Shortcuts", []string{"List"}},
	{"Turn on copy dictation to clipboard", "Preferences", []string{"Set"}},
	{"What is my selected text?", cannotYet, nil},
	{"Make a note with my packing list: socks, charger, passport", "Notes", []string{"CreateWith", "Update"}},
	{"Set Command+Shift+V to open clipboard history", "Shortcuts", []string{"Set"}},
	{"Which background jobs are failing?", "Jobs", []string{"List"}},
	{"Turn off the Weather extension", "Extensions", []string{"Disable"}},
	{"Add the alias cl for Clipboard History", "Shortcuts", []string{"AddAlias"}},
	{"What is on my screen right now?", cannotYet, nil},
}
