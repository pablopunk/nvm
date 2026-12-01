package main

// evalPrompt is one request the evaluation sends, and what a good answer does with it: the Context accessor its program
// should use, or none when the right answer is to say that Nevermind cannot do it yet.
type evalPrompt struct {
	text     string
	accessor string
}

// cannotYet marks a prompt no tool can serve today; the model should say so and run no program.
const cannotYet = ""

// evalPrompts are the fixed requests every run sends, so runs compare over time.
var evalPrompts = []evalPrompt{
	{"Add a snippet with the keyword ;sig that expands to “Best regards”", "Tools"},
	{"What shortcuts do I have?", "Shortcuts"},
	{"Turn on copy dictation to clipboard", "Preferences"},
	{"What is my selected text?", cannotYet},
	{"Make a note with my packing list: socks, charger, passport", "Notes"},
	{"Set Command+Shift+V to open clipboard history", "Shortcuts"},
	{"Which background jobs are failing?", "Jobs"},
	{"Turn off the Weather extension", "Extensions"},
	{"Add the alias cl for Clipboard History", "Shortcuts"},
	{"What is on my screen right now?", cannotYet},
}
