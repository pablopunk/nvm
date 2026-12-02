package main

import (
	"context"
	"errors"

	"github.com/pablopunk/nvm/native/internal/ai/codemode"
	"github.com/pablopunk/nvm/native/internal/features/screentext"
	"github.com/pablopunk/nvm/native/internal/features/selection"
	"github.com/pablopunk/nvm/native/internal/platform"
)

// evalOffers evaluates the conversation as a computer that can read the selected text and the screen offers it.
var evalOffers = codemode.Offers{SelectionRead: true, ScreenRead: true}

// evalSelection is a summon over a text field, so read_selection reaches the dry-run policy; it never reads.
type evalSelection struct{}

func (evalSelection) Current() (selection.Summon, error) {
	return selection.Summon{Generation: 1, Source: platform.SelectionSource{AppName: "TextEdit", PID: 1, LaunchedAt: "1"}}, nil
}

func (evalSelection) Read(context.Context, selection.Summon) (string, error) {
	return "", errors.New("the evaluation reads no selection")
}

// evalScreen is a summon over a window, so read_screen reaches the dry-run policy; it never captures.
type evalScreen struct{}

func (evalScreen) Current() (screentext.Summon, error) {
	return screentext.Summon{Generation: 1, App: platform.WindowApp{PID: 1, Name: "Terminal"}}, nil
}

func (evalScreen) Resolve(_ context.Context, summon screentext.Summon) (screentext.Summon, error) {
	summon.Window = platform.ScreenWindow{AppName: "Terminal", PID: 1, Launch: 1, Number: 1}
	return summon, nil
}

func (evalScreen) Read(context.Context, screentext.Summon) (string, error) {
	return "", errors.New("the evaluation reads no screen")
}
