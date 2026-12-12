package agent

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/pablopunk/nvm/native/internal/backend"
	"github.com/pablopunk/nvm/native/internal/platform/fake"
)

// drawTool returns a text and one picture of what it drew.
func drawTool() Tool {
	return Tool{
		Name: "draw", Label: "Drawing", Schema: json.RawMessage(`{"type":"object","additionalProperties":false}`),
		Run: func(context.Context, json.RawMessage) (Result, error) {
			return Result{Text: "drew 1 card", Pictures: []Picture{{MimeType: "image/png", Data: "iVBORw0K", Caption: "the card"}}}, nil
		},
	}
}

// picturesTurn runs a step that calls draw and echo, then answers, and returns the messages of the second request.
func picturesTurn(t *testing.T, sees bool) []backend.Message {
	t.Helper()
	var runs atomic.Int32
	model := NewScriptedModel(callChunks(call(0, "call_a", "draw", `{}`), call(1, "call_b", "echo", `{"text":"x"}`)), textTurn("Done."))
	s := setup(model, registry(t, drawTool(), echoTool(&runs)), fake.NewClock())
	s.SeesPictures = sees
	drain(t, Start(context.Background(), s, user("draw")))
	return model.Requests()[1].Messages
}

// TestToolPicturesReachAModelThatTakesImagesAfterTheToolAnswers checks a tool's picture follows every answer of the
// step as one user message, so no message comes between a call and its answer.
func TestToolPicturesReachAModelThatTakesImagesAfterTheToolAnswers(t *testing.T) {
	messages := picturesTurn(t, true)
	n := len(messages)
	if messages[n-3].ToolCallID != "call_a" || messages[n-2].ToolCallID != "call_b" || messages[n-1].Role != backend.RoleUser {
		t.Fatalf("messages end with %+v", messages[n-3:])
	}
	if string(messages[n-3].Content) != `"drew 1 card"` {
		t.Fatalf("the tool answer is %s, want its text alone", messages[n-3].Content)
	}
	content := string(messages[n-1].Content)
	if !strings.Contains(content, `"image_url":{"url":"data:image/png;base64,iVBORw0K"}`) || !strings.Contains(content, "the card (draw)") {
		t.Fatalf("pictures message = %s", content)
	}
}

func TestToolPicturesNeverReachAModelThatTakesTextOnly(t *testing.T) {
	messages := picturesTurn(t, false)
	last := messages[len(messages)-1]
	if last.Role != backend.RoleTool || strings.Contains(string(last.Content), "image") {
		t.Fatalf("a text-only model got %+v", last)
	}
}

// TestEnginePicturesAreReadOnceForTheirCall checks an external engine reads a call's pictures once, and none when the
// model takes text only.
func TestEnginePicturesAreReadOnceForTheirCall(t *testing.T) {
	for _, sees := range []bool{true, false} {
		run := &turnRun{turn: &Turn{events: make(chan Event, 16), waiting: map[string]pendingQuestion{}}, ctx: context.Background(),
			setup: Setup{Tools: registry(t, drawTool()), SeesPictures: sees, Clock: fake.NewClock()}.withDefaults()}
		external := externalRun{run: run}
		call := backend.ToolCall{ID: "call_a", Type: "function", Function: backend.ToolFunction{Name: "draw", Arguments: "{}"}}
		if text, status := external.RunCall(call); text != "drew 1 card" || status != CallRan {
			t.Fatalf("RunCall = %q, %s", text, status)
		}
		got := external.CallPictures("call_a")
		if sees != (len(got) == 1) || len(external.CallPictures("call_a")) != 0 {
			t.Fatalf("sees %v: pictures %+v", sees, got)
		}
	}
}
