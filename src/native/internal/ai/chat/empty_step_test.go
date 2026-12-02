package chat

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/fixtures"
)

// The frames below are recorded from the production Fast route (Gemini 2.5 Flash Lite through OpenRouter) on
// 2026-12-02: the step that calls read_clipboard, and the step after its result, which the provider often ends with an
// empty response and no end-of-stream marker.
const (
	recordedClipboardCall = `data: {"id":"gen-1796222055-FPRDbrHuYV44GUZk0vV9","object":"chat.completion.chunk","created":1796222055,"model":"google/gemini-2.5-flash-lite","provider":"Google AI Studio","choices":[{"index":0,"delta":{"content":null,"role":"assistant","tool_calls":[{"index":0,"id":"tool_read_clipboard_Z1Rlp7FJLNkyh5HvmLSQ","type":"function","function":{"name":"read_clipboard","arguments":""}}]},"finish_reason":null,"native_finish_reason":null}]}` + "\n\n" +
		`data: {"id":"gen-1796222055-FPRDbrHuYV44GUZk0vV9","object":"chat.completion.chunk","created":1796222055,"model":"google/gemini-2.5-flash-lite","provider":"Google AI Studio","choices":[{"index":0,"delta":{"content":null,"role":"assistant","tool_calls":[{"index":0,"function":{"arguments":"{}"}}]},"finish_reason":null,"native_finish_reason":null}]}` + "\n\n" +
		`data: {"id":"gen-1796222055-FPRDbrHuYV44GUZk0vV9","object":"chat.completion.chunk","created":1796222055,"model":"google/gemini-2.5-flash-lite","provider":"Google AI Studio","choices":[{"index":0,"delta":{"content":"","role":"assistant"},"finish_reason":"tool_calls","native_finish_reason":"STOP"}]}` + "\n\n" +
		fixtures.DoneFrame
	recordedEmptyResponse = `data: {"id":"gen-1796222086-SbW5UDqKlAWBHszAJsyz","object":"chat.completion.chunk","created":1796222086,"model":"google/gemini-2.5-flash-lite","provider":"Google AI Studio","choices":[],"error":{"code":502,"message":"Provider returned an empty response","metadata":{"error_type":"provider_unavailable"}}}` + "\n\n"
	// recordedEmptyFinish is a step that finishes with no text and no tool call.
	recordedEmptyFinish = `data: {"id":"gen-1796222090-Erew1Ek8aoya1hvJjDvh","object":"chat.completion.chunk","created":1796222090,"model":"google/gemini-2.5-flash-lite","provider":"Google AI Studio","choices":[{"index":0,"delta":{"content":"","role":"assistant"},"finish_reason":"stop","native_finish_reason":"STOP"}]}` + "\n\n" +
		fixtures.DoneFrame
)

const clipboardText = "Violet Kangaroo 2398"

// clipboardRead reads private data and asks first, as read_clipboard does.
func clipboardRead() agent.Tool {
	return agent.Tool{
		Name: "read_clipboard", Label: "Reading the clipboard", Schema: json.RawMessage(`{"type":"object"}`),
		Confirm: true, ReadsPrivateData: true,
		Run: func(context.Context, json.RawMessage) (agent.Result, error) {
			return agent.Result{Text: clipboardText, Outcome: "Read 20 characters"}, nil
		},
	}
}

func recorded(frames string) fixtures.ScriptedReply {
	return fixtures.ScriptedReply{Frames: []string{frames}}
}

// askAboutTheClipboard sends the question, allows the read, and waits for the turn to settle.
func askAboutTheClipboard(t *testing.T, f *fixture) Chat {
	t.Helper()
	chat := f.newChat()
	if err := f.svc.Send(chat.ID, "What is on my clipboard?"); err != nil {
		t.Fatal(err)
	}
	f.awaitState(func(messages []Message) bool { return hasToolWith(messages, StatusAwaiting) })
	if err := f.answerWaiting(chat.ID, true); err != nil {
		t.Fatal(err)
	}
	f.awaitTurn(chat.ID)
	settled, _ := f.svc.Chat(chat.ID)
	return settled
}

// The step after a private read that the provider ends with an empty response is sent again, so the reply uses the
// result instead of ending with no text.
func TestAStepTheProviderEndsEmptyIsSentAgain(t *testing.T) {
	for name, empty := range map[string]string{"empty response": recordedEmptyResponse, "empty finish": recordedEmptyFinish} {
		t.Run(name, func(t *testing.T) {
			script := fixtures.NewScriptedBackend(recorded(recordedClipboardCall), recorded(empty), recorded(empty),
				fixtures.TextReply("Your clipboard says "+clipboardText+"."))
			f := newScriptedFixture(t, toolsOf(t, clipboardRead()), script)
			settled := askAboutTheClipboard(t, f)
			if reply, _ := LastReply(settled); !strings.Contains(reply, clipboardText) {
				t.Fatalf("the reply = %q, want one that uses the clipboard", reply)
			}
			if len(f.settled) != 1 || f.settled[0].Ending != EndFinished {
				t.Fatalf("the turn settled as %+v, want finished", f.settled)
			}
			requests := script.Requests()
			if len(requests) != 4 || requests[3] != requests[1] {
				t.Fatalf("the backend got %d requests; the resent step must be the same request", len(requests))
			}
		})
	}
}

// A provider that keeps ending the step empty fails the turn after EmptyStepResends resends, with how it failed.
func TestAStepThatStaysEmptyFailsAfterItsResends(t *testing.T) {
	script := fixtures.NewScriptedBackend(recorded(recordedClipboardCall), recorded(recordedEmptyResponse),
		recorded(recordedEmptyResponse), recorded(recordedEmptyResponse), fixtures.TextReply("never sent"))
	f := newScriptedFixture(t, toolsOf(t, clipboardRead()), script)
	askAboutTheClipboard(t, f)
	if got := len(script.Requests()); got != 2+agent.EmptyStepResends {
		t.Fatalf("the backend got %d requests, want %d", got, 2+agent.EmptyStepResends)
	}
	var typed *backend.Error
	if len(f.settled) != 1 || !errors.As(f.settled[0].Err, &typed) || typed.Kind != backend.KindServer {
		t.Fatalf("the turn settled as %+v, want the provider's server failure", f.settled)
	}
}

// A step that already sent text is never sent again: the user saw it.
func TestAStepThatSentTextIsNotSentAgain(t *testing.T) {
	script := fixtures.NewScriptedBackend(recorded(recordedClipboardCall),
		fixtures.ScriptedReply{Frames: fixtures.MidStreamErrorFrames("Your clipboard")}, fixtures.TextReply("never sent"))
	f := newScriptedFixture(t, toolsOf(t, clipboardRead()), script)
	askAboutTheClipboard(t, f)
	if got := len(script.Requests()); got != 2 {
		t.Fatalf("the backend got %d requests, want 2", got)
	}
}

// An answer of the backend to the request, such as the AI kill switch, a credit limit or a rate limit, is never sent
// again.
func TestTheBackendsRefusalsAreNotSentAgain(t *testing.T) {
	for name, failure := range map[string]fixtures.ScriptedReply{
		"kill switch":  {Status: 503, ErrorType: "ai_disabled"},
		"credits":      {Status: 402, ErrorType: "insufficient_credits"},
		"rate limited": {Status: 429, ErrorType: "rate_limited"},
		"forbidden":    {Status: 403, ErrorType: "forbidden"},
	} {
		t.Run(name, func(t *testing.T) {
			script := fixtures.NewScriptedBackend(recorded(recordedClipboardCall), failure, fixtures.TextReply("never sent"))
			f := newScriptedFixture(t, toolsOf(t, clipboardRead()), script)
			askAboutTheClipboard(t, f)
			if got := len(script.Requests()); got != 2 {
				t.Fatalf("the backend got %d requests, want 2", got)
			}
		})
	}
}

// A stream that fails before any output, with a typed error frame or cut before its end marker, is sent again.
func TestAStreamThatFailsBeforeOutputIsSentAgain(t *testing.T) {
	typedFrame := `data: {"error":{"type":"server_error","message":"Internal server error"}}` + "\n\n"
	cut := `data: {"object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant"}}]}` + "\n\n"
	for name, failure := range map[string]string{"typed error frame": typedFrame, "cut stream": cut} {
		t.Run(name, func(t *testing.T) {
			script := fixtures.NewScriptedBackend(recorded(recordedClipboardCall), recorded(failure),
				fixtures.TextReply("Your clipboard says "+clipboardText+"."))
			f := newScriptedFixture(t, toolsOf(t, clipboardRead()), script)
			settled := askAboutTheClipboard(t, f)
			if reply, _ := LastReply(settled); !strings.Contains(reply, clipboardText) || len(script.Requests()) != 3 {
				t.Fatalf("reply %q after %d requests, want the clipboard after 3", reply, len(script.Requests()))
			}
		})
	}
}
