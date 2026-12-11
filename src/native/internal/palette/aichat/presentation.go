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
// still arriving. A row is made again only when its entry changes. The arriving reply's row leaves out its text and
// reasoning, which its Markdown and reasoning block read live: a streamed token then changes no row, so the reply's
// view, and how much of it shows, lives as long as the reply instead of starting over, blank, at every token.
type transcriptRow struct {
	index    int
	message  chat.Message
	arriving bool
	// hasText and hasReasoning tell what the arriving reply shows so far, whose text and reasoning the row leaves out.
	hasText, hasReasoning bool
}

// transcriptRowKey keys a row by its place in the transcript.
func transcriptRowKey(row transcriptRow) int { return row.index }

// transcriptRows are the entries the transcript shows now; a binding reading them follows the chat.
func (x *ExtensionChat) transcriptRows() []transcriptRow {
	x.follow()
	messages := x.spec.Messages
	rows := make([]transcriptRow, 0, len(x.presentation.visible))
	for _, index := range x.presentation.visible {
		rows = append(rows, rowOf(messages, index))
	}
	return rows
}

// rowOf is the row of entry index of messages, the arriving reply's without what still streams into it.
func rowOf(messages []chat.Message, index int) transcriptRow {
	m := messages[index]
	if m.Status != chat.StatusStreaming || index != len(messages)-1 {
		return transcriptRow{index: index, message: m}
	}
	row := transcriptRow{index: index, message: m, arriving: true, hasText: strings.TrimSpace(m.Text) != "", hasReasoning: m.Reasoning != ""}
	row.message.Text, row.message.Reasoning = "", ""
	return row
}

// liveMessage is entry index of the transcript now, for a binding that follows what streams into it.
func (x *ExtensionChat) liveMessage(index int) chat.Message {
	x.follow()
	if index < 0 || index >= len(x.spec.Messages) {
		return chat.Message{}
	}
	return x.spec.Messages[index]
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
