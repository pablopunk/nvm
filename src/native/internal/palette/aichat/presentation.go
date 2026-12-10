package aichat

import (
	"reflect"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/pablopunk/nvm/native/internal/ai/chat"
)

type chatPresentation struct {
	visible        []int
	activity       int
	busy, awaiting bool
}

// presentChat separates conversation content from current turn activity without changing the model's transcript.
func presentChat(messages []chat.Message) chatPresentation {
	return presentChatInto(messages, nil)
}

func presentChatInto(messages []chat.Message, visible []int) chatPresentation {
	out := chatPresentation{activity: -1, visible: visible[:0]}
	awaitingIndex := -1
	for i, m := range messages {
		if m.Author == chat.AuthorUser {
			out.activity, out.busy, out.awaiting = -1, false, false
		}
		if m.Author == chat.AuthorTool {
			if m.Tool != nil {
				switch m.Status {
				case chat.StatusRunning:
					out.activity, out.busy = i, true
				case chat.StatusAwaiting:
					out.activity, out.awaiting = i, true
					awaitingIndex = i
				}
			}
			continue
		}
		if m.Author == chat.AuthorAssistant {
			if m.Status == chat.StatusStreaming {
				out.busy = true
				out.activity = -1
				if strings.TrimSpace(m.Text) == "" {
					out.activity = i
				}
			} else if m.Status == chat.StatusStopped || (m.Status == chat.StatusComplete && len(m.Calls) == 0) {
				out.activity, out.busy, out.awaiting = -1, false, false
			}
			if strings.TrimSpace(m.Text) == "" && m.Reasoning == "" && m.Status != chat.StatusStopped {
				continue
			}
		}
		if m.Author == chat.AuthorNotice {
			out.activity, out.busy, out.awaiting = -1, false, false
		}
		out.visible = append(out.visible, i)
	}
	if out.awaiting {
		out.activity = awaitingIndex
	}
	return out
}

// transcriptRow is one entry the transcript shows: its place in the transcript, the entry, and whether it is the reply
// still arriving. A row is made again only when its entry changes, so a streamed token remakes the newest row alone.
type transcriptRow struct {
	index    int
	message  chat.Message
	arriving bool
}

// transcriptRowKey keys a row by its place in the transcript.
func transcriptRowKey(row transcriptRow) int { return row.index }

// transcriptRows are the entries the transcript shows now; a binding reading them follows the chat.
func (x *ExtensionChat) transcriptRows() []transcriptRow {
	x.follow()
	messages := x.spec.Messages
	rows := make([]transcriptRow, 0, len(x.presentation.visible))
	for _, index := range x.presentation.visible {
		m := messages[index]
		rows = append(rows, transcriptRow{index: index, message: m, arriving: m.Status == chat.StatusStreaming && index == len(messages)-1})
	}
	return rows
}

// sameTranscript reports whether two transcripts show the same rows.
func sameTranscript(a, b []transcriptRow) bool { return reflect.DeepEqual(a, b) }

// transcript is the list of the conversation, which follows its end as replies arrive unless the user scrolled away.
func (x *ExtensionChat) transcript() {
	rows := ui.NewMemoFunc(x.transcriptRows, sameTranscript)
	x.page.list = ui.List(rows, transcriptRowKey, func(row transcriptRow, _ ui.ListRow) {
		ui.Column().Style(s.Padding(6, 4)).Children(func() {
			renderMessage(x.page, row)
		})
	}).FollowEnd().Style(s.Grow(1))
}
