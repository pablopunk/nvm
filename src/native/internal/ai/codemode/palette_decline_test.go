package codemode

import (
	"context"
	"fmt"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ai/agent"
)

// declinedTurn is a context of one chat turn that shares its answers and handles across programs; private marks that
// the turn already read private data.
func declinedTurn(private bool) context.Context {
	ctx := agent.WithAnswers(agent.WithHandles(context.Background(), &agent.Handles{}), &agent.Answers{})
	if private {
		data := &agent.PrivateData{}
		data.MarkRead()
		ctx = agent.WithPrivateData(ctx, data)
	}
	return ctx
}

// openBuilderIn opens the builder's entry through a new ref of the turn, with Open for an empty prompt.
func openBuilderIn(t *testing.T, f *fixture, turn context.Context, prompt string) {
	t.Helper()
	ref := searchedRef(t, f, turn, "create extension")
	open := fmt.Sprintf(`ctx.Palette().Open(%q)`, ref)
	if prompt != "" {
		open = fmt.Sprintf(`ctx.Palette().OpenWithPrompt(%q, %q)`, ref, prompt)
	}
	f.runIn(turn, "return nil, "+open)
}

// In a private turn every OpenWithPrompt asks, as it may disclose what the turn read, but a decline still holds: the
// same prompt, written with other spaces around it, is not asked again.
func TestPrivateTurnDeclineOfAPromptHoldsForTheSamePrompt(t *testing.T) {
	f, palette := paletteFixture(t)
	f.steps.decide = decline
	turn := declinedTurn(true)
	openBuilderIn(t, f, turn, "a pomodoro timer")
	openBuilderIn(t, f, turn, "  a pomodoro timer\n")
	if asked := askedRows(f); len(asked) != 1 || len(palette.openedRefs()) != 0 {
		t.Fatalf("asked %+v and opened %v; want one question and nothing opened", asked, palette.openedRefs())
	}
}

// Open and an OpenWithPrompt whose prompt is blank are the same question: a decline of one holds for the other, in a
// private turn and in any other.
func TestDeclinedOpenHoldsForABlankPrompt(t *testing.T) {
	for _, private := range []bool{false, true} {
		f, palette := paletteFixture(t)
		f.steps.decide = decline
		turn := declinedTurn(private)
		openBuilderIn(t, f, turn, "")
		openBuilderIn(t, f, turn, "   ")
		openBuilderIn(t, f, turn, "")
		if asked := askedRows(f); len(asked) != 1 || len(palette.openedRefs()) != 0 {
			t.Fatalf("private %v: asked %+v and opened %v; want one question and nothing opened", private, asked, palette.openedRefs())
		}
	}
}

// A decline in a private turn does not stop a different prompt from asking.
func TestPrivateTurnDeclineAsksAgainForAnotherPrompt(t *testing.T) {
	f, _ := paletteFixture(t)
	f.steps.decide = decline
	turn := declinedTurn(true)
	openBuilderIn(t, f, turn, "a pomodoro timer")
	openBuilderIn(t, f, turn, "a weather widget")
	if asked := askedRows(f); len(asked) != 2 {
		t.Fatalf("asked %+v; want a question for each prompt", asked)
	}
}
