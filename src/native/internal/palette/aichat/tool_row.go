package aichat

import "strings"

var toolActivityLabels = map[string]string{
	"web_search": "Searching the web", "code_search": "Searching code", "fetch_content": "Reading a page",
	"get_search_content": "Reading a search result", "read_extension_api": "Reading the extension API",
	"list_capabilities": "Listing capabilities", "list_shortcuts": "Listing shortcuts", "read_app_logs": "Reading app logs",
	"list_extensions": "Listing extensions", "read_extension": "Reading an extension", "read_current_extension": "Reading the current extension",
	"write_extension": "Writing the extension", "read_preview_run": "Checking the preview run", "remove_extension": "Removing the extension",
	"validate_extension": "Validating the extension", "install_extension": "Installing the extension",
	"read_file": "Reading a file", "search_files": "Searching files", "list_folder": "Listing files", "list_apps": "Finding apps",
	"read_clipboard": "Reading the clipboard", "open_url": "Opening a link", "open_app": "Opening an app",
	"copy_text": "Copying text", "run_program": "Running a program",
	"describe_capabilities": "Reading what Nevermind can do", "read_selection": "Reading the selected text",
	"read_screen": "Reading the text on screen",
}

func humanToolLabel(label, name string) string {
	if label != "" && label != name && !strings.Contains(label, "_") {
		return label
	}
	if activity, ok := toolActivityLabels[name]; ok {
		return activity
	}
	if name == "" {
		name = label
	}
	name = strings.TrimSpace(strings.ReplaceAll(name, "_", " "))
	if name == "" {
		return "Working"
	}
	return "Using " + name
}
