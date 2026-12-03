package codemode

import "strings"

// Offers says which conversation tools outside programs this computer offers, so the prompt and the capability index
// name only those.
type Offers struct {
	// SelectionRead is read_selection: the computer can read the selection of the app the palette opened over.
	SelectionRead bool
	// ScreenRead is read_screen: the computer can capture the window the palette opened over and read its text.
	ScreenRead bool
}

// readSelectionToolName is the conversation tool Offers.SelectionRead stands for.
const readSelectionToolName = "read_selection"

// readScreenToolName is the conversation tool Offers.ScreenRead stands for.
const readScreenToolName = "read_screen"

// ConversationSystemPrompt is a conversation's system prompt when it offers programs: base, then ConversationPrompt.
func ConversationSystemPrompt(base string, offers Offers) string {
	return base + " " + ConversationPrompt(offers)
}

// ConversationPrompt is the part of a conversation's system prompt about Nevermind's own data and what the AI cannot do.
// It names every service the gate allows from the same table, so it cannot go stale when a service is added.
func ConversationPrompt(offers Offers) string {
	return "For Nevermind's own data use " + ToolName + ": " + reachList() + ". " +
		"Use the other tools for file reads, opening apps, web links" + otherToolSources(offers) + ". " +
		"Before a program, call " + CapabilitiesToolName + " for the service's methods and an example. " +
		"Nevermind asks the user before a call deletes, changes a file, setting, shortcut, alias or " +
		"extension, runs a job, opens a palette item, force quits an app, reads window titles, or uses a tool whose " +
		"class asks; if the user declines, stop. " +
		"After a turn reads private data, note edits and sends ask each time; extension code, " +
		"web_search and fetch_content are refused; opening a link still asks. " +
		"No tool reads the " + unreadableSources(offers) + ": say you cannot do that yet."
}

func otherToolSources(offers Offers) string {
	sources := []string{"the clipboard"}
	if offers.SelectionRead {
		sources = append(sources, "selected text")
	}
	if offers.ScreenRead {
		sources = append(sources, "screen")
	}
	if len(sources) == 1 {
		return " and " + sources[0]
	}
	return ", " + joinedList(sources, "and")
}

// unreadableSources names what no tool reads on this computer; the keyboard is never readable.
func unreadableSources(offers Offers) string {
	var sources []string
	if !offers.SelectionRead {
		sources = append(sources, "selected text")
	}
	if !offers.ScreenRead {
		sources = append(sources, "screen")
	}
	return joinedList(append(sources, "keyboard"), "or")
}

// joinedList is items as an English list joined by conjunction: "a", "a or b", "a, b or c".
func joinedList(items []string, conjunction string) string {
	if len(items) == 1 {
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " " + conjunction + " " + items[len(items)-1]
}
