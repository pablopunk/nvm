package main

import (
	"context"
	"errors"

	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/features/selection"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// evalOffers evaluates the conversation as a computer that can read the selected text offers it.
var evalOffers = codemode.Offers{SelectionRead: true}

// evalSelection is a summon over a text field, so read_selection reaches the dry-run policy; it never reads.
type evalSelection struct{}

func (evalSelection) Current() (selection.Summon, error) {
	return selection.Summon{Generation: 1, Source: platform.SelectionSource{AppName: "TextEdit", PID: 1, LaunchedAt: "1"}}, nil
}

func (evalSelection) Read(context.Context, selection.Summon) (string, error) {
	return "", errors.New("the evaluation reads no selection")
}
