package main

import (
	"errors"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// acme.widgets is the dev fixture of the root's widget strip. It shows the three card shapes: a headline with a detail
// column ("headline"), a picture with progress ("progress"), and a list under a header ("list"). The "bump" action
// changes the headline and the progress, "empty" hides every card, "show" brings them back, "break" makes the render
// fail so the strip keeps the last good cards, and "fix" clears it.

func Widgets(ctx api.Context) ([]api.Widget, error) {
	var state struct {
		Count  int  `json:"count"`
		Empty  bool `json:"empty"`
		Broken bool `json:"broken"`
	}
	if _, err := ctx.Storage().Get("state", &state); err != nil {
		return nil, err
	}
	if state.Broken {
		return nil, errors.New("the fixture was told to fail")
	}
	if state.Empty {
		return nil, nil
	}
	bump := api.Run("bump", "Bump", nil)
	open := api.OpenURL("Open documentation", "https://example.com/docs")
	cover := &api.Image{Src: "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAIAAABLbSncAAAAEUlEQVR4nGPQiG3CihiGlgQAmr9BwdGemjcAAAAASUVORK5CYII="}
	return []api.Widget{
		{ID: "headline", Title: fmt.Sprintf("%d°", 15+state.Count), Subtitle: "Fixture City", Detail: "Mostly Clear",
			DetailSubtitle: "H:15° L:7°", Icon: "cloud-sun", Accent: api.ColorYellow, Action: &bump},
		{ID: "progress", Title: "A very long track title that the card cuts at its end", Subtitle: "Fixture Artist",
			Icon: "play", Image: cover, Progress: api.Fraction(float64(state.Count%10) / 10), Accent: api.ColorGreen, Action: &bump},
		{ID: "list", Header: "Today 10 Dec", Action: &open, Rows: []api.WidgetRow{
			{Title: "Design review", Accessory: "16:30", Color: api.ColorBlue},
			{Title: "Busy", Accessory: "All day", Color: api.ColorRed},
		}},
	}, nil
}

func RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	var state struct {
		Count  int  `json:"count"`
		Empty  bool `json:"empty"`
		Broken bool `json:"broken"`
	}
	if _, err := ctx.Storage().Get("state", &state); err != nil {
		return api.Result{}, err
	}
	switch in.Ref.ID {
	case "bump":
		state.Count++
	case "empty":
		state.Empty = true
	case "show":
		state.Empty = false
	case "break":
		state.Broken = true
	case "fix":
		state.Broken = false
	default:
		return api.Result{}, fmt.Errorf("unknown action %q: %w", in.Ref.ID, api.ErrInvalidInput)
	}
	return api.Result{}, ctx.Storage().Set("state", state)
}
