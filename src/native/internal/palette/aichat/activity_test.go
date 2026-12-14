package aichat

import (
	"reflect"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/pablopunk/nvm/native/internal/ai/chat"
	"github.com/pablopunk/nvm/native/internal/design/golden"
	"github.com/pablopunk/nvm/native/internal/search"
)

func activityTool(name string, status chat.Status) chat.Message {
	return chat.Message{Author: chat.AuthorTool, Status: status, Tool: &chat.ToolRun{CallID: name, Name: name, Label: name, Outcome: "Private tool result"}}
}

func TestToolProtocolHistoryIsNeverConversationContent(t *testing.T) {
	for _, status := range []chat.Status{chat.StatusComplete, chat.StatusFailed, chat.StatusRefused, chat.StatusCancelled} {
		messages := []chat.Message{user("Build a toggle"), activityTool("read_extension_api", status), {Author: chat.AuthorAssistant, Text: "The toggle is ready.", Status: chat.StatusComplete}}
		got := presentChat(messages)
		if !reflect.DeepEqual(got.visible, []int{0, 2}) || got.activity != -1 || got.busy {
			t.Fatalf("%s presentation = %+v", status, got)
		}
		if messages[1].Tool.Outcome != "Private tool result" {
			t.Fatal("presentation mutated model history")
		}
	}
}

func TestCurrentToolReplacesEarlierActivityAndApprovalRemainsActionable(t *testing.T) {
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	messages := []chat.Message{user("Build a toggle"), activityTool("read_extension_api", chat.StatusComplete), activityTool("write_extension", chat.StatusRunning)}
	x.SetSpec(ExtensionChatSpec{Messages: messages})
	if x.presentation.activity != 2 || !x.streaming() || x.awaitingAnswer() {
		t.Fatalf("running state = %+v", x.presentation)
	}
	messages[2].Status = chat.StatusAwaiting
	x.SetSpec(ExtensionChatSpec{Messages: messages, Allow: allowNothing, KeyboardAllow: true})
	if x.streaming() || !x.awaitingAnswer() || x.canSend("") {
		t.Fatalf("approval state = %+v", x.presentation)
	}
	messages = append(messages, chat.Message{Author: chat.AuthorNotice, Notice: &chat.Notice{Title: "Stopped", Message: "The request stopped"}})
	x.SetSpec(ExtensionChatSpec{Messages: messages})
	if x.presentation.activity != -1 || x.streaming() || x.awaitingAnswer() {
		t.Fatalf("terminal state = %+v", x.presentation)
	}
}

func TestLiveActivityTransitionsSettleAndRespectReducedMotion(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		x := NewExtensionChat(nil, func() time.Time { return goldenNow })
		tester := ui.NewTester(func() { ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { x.activity() }) }, 360, 100)
		tester.SetPreferences(ui.Preferences{ReduceMotion: reduced})
		x.SetSpec(ExtensionChatSpec{Messages: []chat.Message{activityTool("read_extension_api", chat.StatusAwaiting)}})
		tester.Frame()
		if !tester.HasText("Reading the extension API") {
			t.Fatal("live tool was not human readable")
		}
		x.SetSpec(ExtensionChatSpec{Messages: []chat.Message{activityTool("write_extension", chat.StatusAwaiting)}})
		tester.Frame()
		if !tester.HasText("Writing the extension") {
			t.Fatal("next activity did not replace the previous one")
		}
		if reduced && tester.FrameRequested() {
			t.Fatal("reduced-motion tool status kept animating")
		}
		tester.Advance(300 * time.Millisecond)
		if tester.FrameRequested() {
			t.Fatal("status replacement did not settle")
		}
		x.SetSpec(ExtensionChatSpec{Messages: []chat.Message{activityTool("write_extension", chat.StatusComplete)}})
		tester.Frame()
		tester.Advance(300 * time.Millisecond)
		if tester.HasText("Writing the extension") || tester.FrameRequested() {
			t.Fatal("completed activity or its frame loop remained")
		}
	}
}

func TestLiveActivityChatGoldens(t *testing.T) {
	for _, state := range []string{"running", "approval", "settled"} {
		t.Run(state, func(t *testing.T) {
			r := newRig(t, nil)
			x := NewExtensionChat(func(text func() string, _ func() bool) { ui.Text(text).Style(s.FontSize(13)) }, func() time.Time { return goldenNow })
			messages := []chat.Message{user("Build a Tailscale toggle"), {Author: chat.AuthorAssistant, Text: "I’ll use the current settings for the toggle.", Status: chat.StatusComplete}, activityTool("read_extension_api", chat.StatusComplete), activityTool("write_extension", chat.StatusRunning)}
			if state == "approval" {
				messages[3].Status = chat.StatusAwaiting
				messages[3].Tool.Outcome = "Allow creating the Tailscale toggle?"
				messages[3].Tool.ApprovalToken = "q1"
			}
			if state == "settled" {
				messages[3].Status = chat.StatusComplete
				messages = append(messages, chat.Message{Author: chat.AuthorAssistant, Text: "The Tailscale toggle is ready.", Status: chat.StatusComplete})
			}
			x.SetSpec(ExtensionChatSpec{Title: "Tailscale toggle", Messages: messages, Allow: allowNothing, KeyboardAllow: true})
			r.open(x.View())
			golden.AssertMatrix(t, "tool-activity-"+state, r.palette.View, pageGoldens)
		})
	}
}

// A waiting question wins the activity row over a call that still runs, and its Allow answers that question's token.
func TestApprovalWinsOverConcurrentActivity(t *testing.T) {
	allowed := ""
	x := NewExtensionChat(nil, func() time.Time { return goldenNow })
	waiting := activityTool("read_clipboard", chat.StatusAwaiting)
	waiting.Tool.ApprovalToken = "q1"
	x.SetSpec(ExtensionChatSpec{Messages: []chat.Message{waiting, activityTool("search_files", chat.StatusRunning)},
		Allow: func(_ search.Host, token string) { allowed = token }})
	if x.presentation.activity != 0 {
		t.Fatal("concurrent activity hid the approval")
	}
	x.primaryKey()
	x.footerPrimary()
	if allowed != "q1" {
		t.Fatalf("Allow answered %q; want the waiting question q1", allowed)
	}
}

// allowNothing stands in for the host's Allow of the built-in chat page, which these tests never press.
func allowNothing(search.Host, string) {}
