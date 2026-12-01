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
		"Before you write a program for a service, call " + CapabilitiesToolName + " once for its methods and a working example. " +
		"Reads and note edits run at once. Nevermind asks the user before a call deletes, changes a setting, shortcut, alias or " +
		"extension, runs a job, or uses a tool whose class asks; if the user declines, stop and say so. " +
		"After a turn reads private data, such as clipboard history, it cannot run extension code until the next message. " +
		"No tool reads the selected text, the screen or the keyboard: say plainly that you cannot do that yet."
}
