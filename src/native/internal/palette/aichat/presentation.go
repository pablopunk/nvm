package aichat

import (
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

func (x *ExtensionChat) transcript() {
	visible := x.presentation.visible
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(visible) == 0 {
		ui.Column().Style(s.Grow(1))
		return
	}
	// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
	ui.List(&x.page.list, len(visible), func(i int) {
		index := visible[i]
		ui.Column().Key(index).Style(s.Padding(6, 4)).Children(func() {
			renderMessage(x.page, index, x.spec.Messages[index], index == len(x.spec.Messages)-1)
		})
	}).Style(s.Grow(1))
}
