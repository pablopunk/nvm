package main

// builderCase is one extension a user asks a fresh builder chat for, as they would type it into the palette's new
// extension entry.
type builderCase struct {
	// id names the case in the output folders and the report.
	id string
	// kind is the surface the request mainly asks for: command, widget, menubar or automation.
	kind   string
	prompt string
	// query is what the user types into the palette to use the extension, for one that answers search; the probe
	// searches it.
	query string
}

// builderCases cover each surface an extension draws or runs on, with requests that read local data, the network and
// commands, keep state, and take input, so a model that only knows one kind of extension scores low.
var builderCases = []builderCase{
	{id: "unit-converter", kind: "command", prompt: "A unit converter: I type something like 10 km in miles or 72 f to c and it shows the answer as I type, and enter copies it.", query: "10 km in miles"},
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
	{id: "clipboard-base64", kind: "command", prompt: "Commands to base64 encode and decode what is on my clipboard, putting the result back on the clipboard."},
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
