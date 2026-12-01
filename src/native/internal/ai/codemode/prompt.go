package codemode

// ConversationSystemPrompt is a conversation's system prompt when it offers programs: base, then ConversationPrompt.
func ConversationSystemPrompt(base string) string {
	return base + " " + ConversationPrompt()
}

// ConversationPrompt is the part of a conversation's system prompt about Nevermind's own data and what the AI cannot do.
// It names every service the gate allows from the same table, so it cannot go stale when a service is added.
func ConversationPrompt() string {
	return "For Nevermind's own data use " + ToolName + ": " + reachList() + ". " +
		"Use the other tools for files, apps, web links and the clipboard. " +
		"Before a program for a service, call " + CapabilitiesToolName + " for its methods and an example. " +
		"Reads and note edits run at once; a sensitive read asks once per exact call per turn. " +
		"Nevermind asks the user before a call deletes, changes a setting, shortcut, alias or " +
		"extension, runs a job, or uses a tool whose class asks; if the user declines, stop and say so. " +
		"After a turn reads private data, note edits and sends ask each time; extension code, " +
		"web_search and fetch_content are refused for the turn; opening a link still asks. " +
		"read_selection reads the text selected in the app the palette opened over, replace_selection replaces it; both ask. " +
		"No tool reads the screen or keyboard: say you cannot do that yet."
}
