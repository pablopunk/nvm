package codemode

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestThePromptSaysTheScreenIsReadableOnlyWhereItIsAndNeverTheKeyboard(t *testing.T) {
	contains(t, ConversationPrompt(Offers{ScreenRead: true}), "the clipboard and the text on screen", "No tool reads the selected text or keyboard")
	contains(t, ConversationPrompt(Offers{SelectionRead: true, ScreenRead: true}),
		"the clipboard, selected text and the text on screen", "No tool reads the keyboard:")
	if strings.Contains(ConversationPrompt(Offers{SelectionRead: true}), "text on screen") {
		t.Fatal("the prompt offers the screen where it cannot be read")
	}
}

func TestTheIndexPointsAtReadScreenOnlyWhereItIsOffered(t *testing.T) {
	for _, offers := range []Offers{{}, {ScreenRead: true}} {
		tool := CapabilitiesTool(offers)
		_, err := tool.Run(context.Background(), json.RawMessage(`{"service":"Screen"}`))
		if err == nil || strings.Contains(err.Error(), readScreenToolName) != offers.ScreenRead {
			t.Fatalf("offers %+v: unknown service error %v", offers, err)
		}
		index, err := tool.Run(context.Background(), json.RawMessage(`{}`))
		if err != nil || strings.Contains(index.Text, readScreenToolName) != offers.ScreenRead {
			t.Fatalf("offers %+v: the whole index names read_screen = %v (%v)", offers, !offers.ScreenRead, err)
		}
	}
}
