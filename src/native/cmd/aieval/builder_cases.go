package main

// builderCase is one extension a user asks a fresh builder chat for, as they would type it into the palette's new
// extension entry.
type builderCase struct {
	// id names the case in the output folders and the report.
	id string
	// kind is the surface the request mainly asks for.
	kind   string
	prompt string
	// query is what the user types into the palette to use the extension, for one that answers search; the probe
	// searches it.
	query string
	// answer is a distinctive fragment that should appear in a result title or subtitle.
	answer string
}

// builderCases cover each surface an extension draws or runs on, with requests that read local data, the network and
// commands, keep state, and take input, so a model that only knows one kind of extension scores low.
var builderCases = []builderCase{
	{id: "unit-converter", kind: "command", prompt: "A unit converter: I type something like 10 km in miles or 72 f to c and it shows the answer as I type, and enter copies it.", query: "10 km in miles", answer: "6.21"},
	{id: "password-generator", kind: "command", prompt: "A password generator. Show a few strong passwords with different lengths, some with symbols and some easy to type, and copy the one I pick."},
	{id: "todo-list", kind: "command", prompt: "A simple todo list: add todos, mark them done, delete them. Keep them between restarts."},
	{id: "hacker-news", kind: "command", prompt: "Show the top Hacker News stories with their points and comment counts, and open the story or its comments."},
	{id: "pomodoro", kind: "command", prompt: "A pomodoro timer: start a 25 minute focus session or a 5 minute break, show how much time is left, and notify me when it ends."},
	{id: "emoji-search", kind: "command", prompt: "Search emoji by name or keyword and copy the one I pick.", query: "rocket"},
	{id: "world-clock", kind: "widget", prompt: "A widget with the time in Madrid, New York and Tokyo."},
	{id: "system-stats", kind: "widget", prompt: "A widget showing how full my disk is and how much memory is in use."},
	{id: "github-reviews", kind: "widget", prompt: "A widget with the GitHub pull requests waiting for my review, using gh."},
	{id: "focus-menubar", kind: "menubar", prompt: "A menu bar item that shows how many minutes I have focused today, with start and stop focus actions."},
	{id: "morning-weather", kind: "automation", prompt: "Every weekday at 8:30, notify me with today's weather forecast for Madrid."},
	{id: "clipboard-base64", kind: "action", prompt: "Commands to base64 encode and decode what is on my clipboard, putting the result back on the clipboard."},
	{id: "timestamp-search", kind: "command", prompt: "When I type 'unix' and a Unix timestamp, show the UTC date and time in a search result. Enter should copy the ISO timestamp.", query: "unix 1704067200", answer: "2024-01-01"},
	{id: "contrast-search", kind: "command", prompt: "When I type 'contrast' followed by two hex colors, show the WCAG contrast ratio and whether it meets AA for normal text. Enter should copy the result.", query: "contrast #000000 #ffffff", answer: "21"},
	{id: "snippets", kind: "command", prompt: "A palette list to search reusable text snippets. Start with a couple of examples. Enter copies a snippet. Let me add, rename, and delete snippets using the action menu, and keep my changes between restarts."},
	{id: "reading-list", kind: "command", prompt: "A reading list for links I save. Show unread links first, let me filter by title, open the selected link with Enter, and mark it read or remove it from the actions menu. Keep the list between restarts."},
}

// builderCaseByID finds a case by id.
func builderCaseByID(id string) (builderCase, bool) {
	for _, c := range builderCases {
		if c.id == id {
			return c, true
		}
	}
	return builderCase{}, false
}
