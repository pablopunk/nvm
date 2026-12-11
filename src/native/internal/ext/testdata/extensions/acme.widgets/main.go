package main

import (
	"errors"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// acme.widgets is the dev fixture of the root's widget strip. It shows a headline with a detail column ("headline"), a
// picture with progress ("progress") and a list under a header whose rows run actions ("list"). Its "rich" action
// swaps them for the other shapes: two ring stats ("rings"), a sparkline ("chart") and a list of five rows that pages
// ("agenda"); "plain" swaps back. The "bump" action changes the headline and the progress, "empty" hides every card,
// "show" brings them back, "break" makes the render fail so the strip keeps the last good cards, and "fix" clears it.

type fixtureState struct {
	Count  int  `json:"count"`
	Empty  bool `json:"empty"`
	Broken bool `json:"broken"`
	Rich   bool `json:"rich"`
}

func Widgets(ctx api.Context) ([]api.Widget, error) {
	var state fixtureState
	if _, err := ctx.Storage().Get("state", &state); err != nil {
		return nil, err
	}
	if state.Broken {
		return nil, errors.New("the fixture was told to fail")
	}
	if state.Empty {
		return nil, nil
	}
	if state.Rich {
		return richWidgets(), nil
	}
	bump := api.Run("bump", "Bump", nil)
	rich := api.Run("rich", "Show Rich Cards", nil)
	join := api.Run("bump", "Join Design review", nil)
	open := api.OpenURL("Open documentation", "https://example.com/docs")
	cover := &api.Image{Src: "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAIAAABLbSncAAAAEUlEQVR4nGPQiG3CihiGlgQAmr9BwdGemjcAAAAASUVORK5CYII="}
	return []api.Widget{
		{ID: "headline", Title: fmt.Sprintf("%d°", 15+state.Count), Subtitle: "Fixture City", Detail: "Mostly Clear",
			DetailSubtitle: "H:15° L:7°", Icon: "cloud-sun", Accent: api.ColorYellow, Action: &bump, Actions: []api.Action{rich}},
		{ID: "progress", Title: "A very long track title that the card cuts at its end", Subtitle: "Fixture Artist",
			Icon: "play", Image: cover, Progress: api.Fraction(float64(state.Count%10) / 10), Accent: api.ColorGreen, Action: &bump},
		{ID: "list", Header: "Today 10 Dec", Action: &open, Rows: []api.WidgetRow{
			{Title: "Design review", Accessory: "16:30", Color: api.ColorBlue, Action: &join},
			{Title: "Busy", Accessory: "All day", Color: api.ColorRed},
		}},
	}, nil
}

// richWidgets are the ring, chart and paged list cards.
func richWidgets() []api.Widget {
	plain := api.Run("plain", "Show Plain Cards", nil)
	var agenda []api.WidgetRow
	for i, title := range []string{"Standup", "Design review", "Lunch", "Planning", "Retro"} {
		join := api.Run("bump", "Join "+title, nil)
		agenda = append(agenda, api.WidgetRow{Title: title, Accessory: fmt.Sprintf("%d:00", 9+2*i), Color: api.ColorTeal, Action: &join})
	}
	return []api.Widget{
		{ID: "rings", Accent: api.ColorPurple, Actions: []api.Action{plain}, Rings: []api.WidgetRing{
			{Value: "9,982", Label: "of 16,000 credits", Fraction: 9982.0 / 16000},
			{Value: "9%", Label: "Weekly", Fraction: 0.09, Color: api.ColorGreen},
		}},
		{ID: "chart", Header: "S&P 500", Title: "7,046.57", Detail: "−2.91%", Accent: api.ColorRed, Actions: []api.Action{plain},
			Chart: []float64{7258, 7241, 7266, 7230, 7202, 7188, 7150, 7171, 7120, 7098, 7046.57}},
		{ID: "agenda", Header: "This week", Actions: []api.Action{plain}, Rows: agenda},
	}
}

func RunAction(ctx api.Context, in api.Invocation) (api.Result, error) {
	var state fixtureState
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
	case "rich":
		state.Rich = true
	case "plain":
		state.Rich = false
	default:
		return api.Result{}, fmt.Errorf("unknown action %q: %w", in.Ref.ID, api.ErrInvalidInput)
	}
	return api.Result{}, ctx.Storage().Set("state", state)
}
