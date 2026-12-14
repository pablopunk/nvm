package aichat

import (
	"strings"
	"unicode/utf8"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
)

// statusLineHeight is the fixed height of the live status line. The line keeps its room while the chat shows, so a turn
// that starts, moves from a tool to text, or ends never moves the transcript above it.
const statusLineHeight = 20

// statusDetailRunes bounds the detail the status line shows after its label.
const statusDetailRunes = 160

// liveStatus is what the status line says while a turn runs: a step, and what the step works on. The model's reasoning
// and its tool calls show here only while they run; the conversation never keeps them.
type liveStatus struct {
	label, detail string
	icon          string
	awaiting      bool
}

// toolStepIcons are the Lucide icons of the tool steps, by the kind of work they do.
var toolStepIcons = map[string]string{
	"web_search": "globe", "fetch_content": "globe", "get_search_content": "globe", "open_url": "link",
	"code_search": "code", "read_extension_api": "book-open", "describe_capabilities": "book-open", "list_capabilities": "book-open",
	"read_file": "file-text", "search_files": "search", "list_folder": "folder-open",
	"list_extensions": "puzzle", "read_extension": "puzzle", "read_current_extension": "puzzle",
	"write_extension": "pencil", "validate_extension": "list-checks", "install_extension": "package-check",
	"remove_extension": "trash-2", "read_preview_run": "eye", "read_app_logs": "scroll-text",
	"list_apps": "app-window", "open_app": "app-window", "read_clipboard": "clipboard", "copy_text": "clipboard",
	"run_program": "terminal", "read_selection": "text-select", "read_screen": "monitor", "list_shortcuts": "keyboard",
}

// toolStepIcon is the icon of the tool step called name, or a wrench for a tool it does not know.
func toolStepIcon(name string) string {
	if icon, ok := toolStepIcons[name]; ok {
		return icon
	}
	return "wrench"
}

// statusOf is the live status of the turn presentation describes in messages, and false when no turn runs.
func statusOf(messages []chat.Message, presentation chatPresentation, answering bool) (liveStatus, bool) {
	if presentation.activity >= 0 {
		return stepStatus(messages[presentation.activity]), true
	}
	if presentation.busy {
		return liveStatus{label: "Writing", icon: "sparkles"}, true
	}
	if answering && !presentation.awaiting {
		return liveStatus{label: "Working", icon: "sparkles"}, true
	}
	return liveStatus{}, false
}

// stepStatus is the status of the step m stands for: a tool call, with what it works on, or a reply still thinking,
// with the newest line of its reasoning. A call waiting for an answer leaves its request to the question under the line.
func stepStatus(m chat.Message) liveStatus {
	if m.Tool == nil {
		return liveStatus{label: "Thinking", icon: "brain", detail: newestLine(m.Reasoning)}
	}
	status := liveStatus{label: humanToolLabel(m.Tool.Label, m.Tool.Name), icon: toolStepIcon(m.Tool.Name)}
	if m.Status == chat.StatusAwaiting {
		status.awaiting = true
		return status
	}
	status.detail = oneLine(m.Tool.Input)
	return status
}

// markdownMarks are the Markdown marks the status line drops from a line of reasoning, which it shows as plain text.
var markdownMarks = strings.NewReplacer("**", "", "__", "", "`", "")

// newestLine is the last line of text with words in it, without Markdown marks, bounded for the status line.
func newestLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.Trim(markdownMarks.Replace(lines[i]), "*_#>- \t"); line != "" {
			return newestRunes(line, statusDetailRunes)
		}
	}
	return ""
}

// oneLine is text on one line, bounded for the status line from its start.
func oneLine(text string) string {
	flat := strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(flat) <= statusDetailRunes {
		return flat
	}
	return string([]rune(flat)[:statusDetailRunes]) + "…"
}

// newestRunes is the end of text, at most n runes, marked when cut: the words being written are the newest.
func newestRunes(text string, n int) string {
	runes := []rune(text)
	if len(runes) <= n {
		return text
	}
	return "…" + string(runes[len(runes)-n:])
}
