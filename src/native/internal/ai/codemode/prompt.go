package codemode

// Offers says which conversation tools outside programs this computer offers, so the prompt and the capability index
// name only those.
type Offers struct {
	// SelectionRead is read_selection: the computer can read the selection of the text field the palette held.
	SelectionRead bool
}

// readSelectionToolName is the conversation tool Offers.SelectionRead stands for.
const readSelectionToolName = "read_selection"

// ConversationSystemPrompt is a conversation's system prompt when it offers programs: base, then ConversationPrompt.
func ConversationSystemPrompt(base string, offers Offers) string {
	return base + " " + ConversationPrompt(offers)
}

// ConversationPrompt is the part of a conversation's system prompt about Nevermind's own data and what the AI cannot do.
// It names every service the gate allows from the same table, so it cannot go stale when a service is added.
func ConversationPrompt(offers Offers) string {
	return "For Nevermind's own data use " + ToolName + ": " + reachList() + ". " +
		"Use the other tools for files, apps, web links" + otherToolSources(offers) + ". " +
		"Before a program for a service, call " + CapabilitiesToolName + " for its methods and an example. " +
		"Reads and note edits run at once; a sensitive read asks once per exact call per turn. " +
		"Nevermind asks the user before a call deletes, changes a setting, shortcut, alias or " +
		"extension, runs a job, or uses a tool whose class asks; if the user declines, stop and say so. " +
		"After a turn reads private data, note edits and sends ask each time; extension code, " +
		"web_search and fetch_content are refused for the turn; opening a link still asks. " +
		"No tool reads the " + unreadableSources(offers) + ": say you cannot do that yet."
}

func otherToolSources(offers Offers) string {
	if offers.SelectionRead {
		return ", the clipboard and selected text"
	}
	return " and the clipboard"
}

func unreadableSources(offers Offers) string {
	if offers.SelectionRead {
		return "screen or keyboard"
	}
	return "selected text, screen or keyboard"
}
