package aichat

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
)

// statusLineHeight is the fixed height of the live status line. The line keeps its room while the chat shows, so a turn
// that starts, moves from a tool to text, or ends never moves the transcript above it.
const statusLineHeight = 20

// statusDetailRunes bounds the detail the status line shows after its label.
const statusDetailRunes = 160

// liveStatus is what the status line says while a turn runs: a step, what the step works on, and when the turn began.
// The model's reasoning and its tool calls show here only while they run; the conversation never keeps them.
type liveStatus struct {
	label, detail string
	awaiting      bool
	since         time.Time
}

// statusOf is the live status of the turn presentation describes in messages, and false when no turn runs.
func statusOf(messages []chat.Message, presentation chatPresentation, answering bool) (liveStatus, bool) {
	status, live := currentStep(messages, presentation, answering)
	status.since = turnStart(messages)
	return status, live
}

// currentStep is the step the running turn is on, and false when no turn runs.
func currentStep(messages []chat.Message, presentation chatPresentation, answering bool) (liveStatus, bool) {
	if presentation.activity >= 0 {
		return stepStatus(messages[presentation.activity]), true
	}
	if presentation.busy {
		return liveStatus{label: "Writing"}, true
	}
	if answering && !presentation.awaiting {
		return liveStatus{label: "Working"}, true
	}
	return liveStatus{}, false
}

// turnStart is when the user sent the message the newest turn answers, or the zero time.
func turnStart(messages []chat.Message) time.Time {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Author == chat.AuthorUser {
			return messages[i].At
		}
	}
	return time.Time{}
}

// stepStatus is the status of the step m stands for: a tool call, with what it works on, or a reply still thinking,
// with the newest line of its reasoning. A call waiting for an answer leaves its request to the question under the line.
func stepStatus(m chat.Message) liveStatus {
	if m.Tool == nil {
		return liveStatus{label: "Thinking", detail: newestLine(m.Reasoning)}
	}
	status := liveStatus{label: humanToolLabel(m.Tool.Label, m.Tool.Name)}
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

// elapsedAfter is how long a turn must run before the status line shows how long it has run.
const elapsedAfter = 3 * time.Second

// elapsedLabel is how long a turn that began at since has run at now, as 12s or 1m 04s, or nothing in its first
// seconds or when its start is unknown.
func elapsedLabel(since, now time.Time) string {
	if since.IsZero() || now.Sub(since) < elapsedAfter {
		return ""
	}
	secs := int(now.Sub(since) / time.Second)
	if secs < 60 {
		return fmt.Sprintf("%ds", secs)
	}
	return fmt.Sprintf("%dm %02ds", secs/60, secs%60)
}
