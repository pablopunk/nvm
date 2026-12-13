package aichats

import (
	"slices"
	"testing"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

func askCommandIDs(caps map[string]bool) []string {
	ctx := contextWith()
	ctx.caps = caps
	var ids []string
	for _, command := range askAboutCommands(ctx) {
		ids = append(ids, command.ID)
	}
	return ids
}

func TestAskAboutCommandsAreOmittedWhereTheComputerCannotReadWhatTheyAttach(t *testing.T) {
	cases := []struct {
		name string
		caps map[string]bool
		want []string
	}{
		{"nothing readable", nil, nil},
		{"selection only (Linux)", map[string]bool{capAskSelection: true}, []string{CommandAskAboutSelection}},
		{"window only", map[string]bool{capAskScreen: true}, []string{CommandAskAboutScreen}},
		{"both (macOS)", map[string]bool{capAskSelection: true, capAskScreen: true},
			[]string{CommandAskAboutThis, CommandAskAboutSelection, CommandAskAboutScreen}},
	}
	for _, c := range cases {
		if got := askCommandIDs(c.caps); !slices.Equal(got, c.want) {
			t.Errorf("%s: commands = %v; want %v", c.name, got, c.want)
		}
	}
}

func TestAskAboutRunsAsAChatActionThatCapturesAndNeverAsksAgain(t *testing.T) {
	ctx := contextWith()
	for id, want := range map[string]api.ChatContext{
		CommandAskAboutThis:      {Selection: true, Screen: true},
		CommandAskAboutSelection: {Selection: true},
		CommandAskAboutScreen:    {Screen: true},
	} {
		result, err := Extension{}.RunAction(ctx, api.Invocation{Ref: api.ActionRef{ID: id}})
		if err != nil || result.Next == nil || result.Next.Kind != api.ActionChat || result.Next.Op != api.ChatNew {
			t.Fatalf("%s: result = %+v, %v; want a new chat action", id, result, err)
		}
		if got := result.Next.Chat.Context; got == nil || *got != want || result.Next.Chat.Prompt != "" || result.Next.Confirm != nil {
			t.Errorf("%s: action = %+v; want context %+v, no prompt, no confirmation", id, result.Next.Chat, want)
		}
	}
}
