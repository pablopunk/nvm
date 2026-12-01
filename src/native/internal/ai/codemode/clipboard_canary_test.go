package codemode

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/ext/manager"
)

// clipboardCanary is a clipboard item's text, which the extension's failure quotes.
const clipboardCanary = "canary-4f1d-private-clipboard-text"

// The text of a clipboard item the copy puts back never reaches the model or the question, which the host writes from
// the arguments alone: not when the user allows, refuses or does not answer, and not when the copy fails quoting it.
func TestAClipboardCopysTextNeverReachesTheModel(t *testing.T) {
	answers := map[string]func(*agent.Turn, agent.Event){
		"allow":     func(turn *agent.Turn, event agent.Event) { turn.Decide(event.Call.ID, true) },
		"refuse":    func(turn *agent.Turn, event agent.Event) { turn.Decide(event.Call.ID, false) },
		"no answer": func(*agent.Turn, agent.Event) {},
	}
	for name, answer := range answers {
		for _, fails := range []bool{false, true} {
			t.Run(name+map[bool]string{true: " and the copy fails"}[fails], func(t *testing.T) {
				source := &clipboardSource{}
				if fails {
					source.failure = errors.New("the clipboard is busy copying " + clipboardCanary)
				}
				f := newTurnFixture(t, copyHistoryItem, func(opts *Options) {
					opts.Tools = manager.NewAIToolHost(func() manager.AIToolSource { return source })
					opts.ApprovalWait = 100 * time.Millisecond
				})
				turn := f.start()
				events := drive(turn, func(event agent.Event) { answer(turn, event) })
				if question := endOf(t, events, "Using an extension tool").Call.Input; !strings.Contains(question, `with {"id":"a"}`) {
					t.Fatalf("the user's question %q does not show the call's arguments", question)
				}
				requests, _ := json.Marshal(f.model.Requests())
				if strings.Contains(string(requests), clipboardCanary) {
					t.Fatalf("the model read the clipboard item's text: %s", f.toolResult(t))
				}
				if result := f.toolResult(t); !strings.Contains(result, "“copy-clipboard-item” of") {
					t.Fatalf("the model cannot tell which call it was: %s", result)
				}
			})
		}
	}
}
