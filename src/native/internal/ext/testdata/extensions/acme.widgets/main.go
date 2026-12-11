package main

import (
	"errors"
	"fmt"

	"github.com/pablopunk/nvm/native/internal/ext/api"
)

// acme.widgets is the dev fixture of the root's widget strip, one card of each type. It shows a Stat ("headline"), a
// Media card with art and progress ("progress") and a List whose items run actions ("list"). Its "rich" action swaps
// them for a Gauge of two rings ("rings"), a Trend ("chart") and a List of five items that pages ("agenda"); "long"
// swaps them for cards at their limits, with a long title beside the widest badge; "plain" swaps back. The "bump"
// action changes the stat and the progress, "empty" hides every card, "show" brings them back, "break" makes the render
// fail so the strip keeps the last good cards marked stale (the long stat offers it as "Fail Renders"), "refuse" returns
// a card of no type, which the host refuses and replaces with its card asking for an update (the long stat offers it as
// "Refuse Renders"), and "fix" clears both.

type fixtureState struct {
	Count  int  `json:"count"`
	Empty  bool `json:"empty"`
	Broken bool `json:"broken"`
	// Refused makes Widgets return a card of no type, as an extension written before the card types would.
	Refused bool `json:"refused"`
	Rich    bool `json:"rich"`
	Long    bool `json:"long"`
}

func Widgets(ctx api.Context) ([]api.Widget, error) {
	var state fixtureState
	if _, err := ctx.Storage().Get("state", &state); err != nil {
		return nil, err
	}
	switch {
	case state.Broken:
		return nil, errors.New("the fixture was told to fail")
	case state.Refused:
		return []api.Widget{{ID: "untyped", Accent: api.ColorBlue}}, nil
	case state.Empty:
		return nil, nil
	case state.Long:
		return longWidgets(), nil
	case state.Rich:
		return richWidgets(), nil
	}
	bump := api.Run("bump", "Bump", nil)
	rich := api.Run("rich", "Show Rich Cards", nil)
	long := api.Run("long", "Show Long Cards", nil)
	join := api.Run("bump", "Join Design review", nil)
	open := api.OpenURL("Open documentation", "https://example.com/docs")
	cover := &api.Image{Src: "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAgAAAAICAIAAABLbSncAAAAEUlEQVR4nGPQiG3CihiGlgQAmr9BwdGemjcAAAAASUVORK5CYII="}
	return []api.Widget{
		{ID: "headline", Accent: api.ColorYellow, Actions: []api.Action{bump, rich, long},
			Stat: &api.StatCard{Value: fmt.Sprintf("%d°", 15+state.Count), Label: "Fixture City", Detail: "H:15° L:7°", Icon: "cloud-sun"}},
		{ID: "progress", Accent: api.ColorGreen, Actions: []api.Action{bump},
			Media: &api.MediaCard{Title: "A very long track title that the card cuts at its end", Subtitle: "Fixture Artist", Art: cover,
				Progress: api.Fraction(float64(state.Count%10) / 10)}},
		{ID: "list", Actions: []api.Action{open}, List: &api.ListCard{Header: "Today 10 Dec", Items: []api.ListItem{
			{Title: "Design review", Badge: "16:30", Color: api.ColorBlue, Action: &join},
			{Title: "Busy", Badge: "All day", Color: api.ColorRed},
		}}},
	}, nil
}

// richWidgets are the gauge, trend and paged list cards.
func richWidgets() []api.Widget {
	plain, long := api.Run("plain", "Show Plain Cards", nil), api.Run("long", "Show Long Cards", nil)
	var agenda []api.ListItem
	for i, title := range []string{"Standup", "Design review", "Lunch", "Planning", "Retro"} {
		join := api.Run("bump", "Join "+title, nil)
		agenda = append(agenda, api.ListItem{Title: title, Badge: fmt.Sprintf("%d:00", 9+2*i), Color: api.ColorTeal, Action: &join})
	}
	return []api.Widget{
		{ID: "rings", Accent: api.ColorPurple, Actions: []api.Action{plain, long}, Gauge: &api.GaugeCard{Rings: []api.GaugeRing{
			{Value: "9,982", Label: "of 16,000 credits", Fraction: 9982.0 / 16000},
			{Value: "9%", Label: "Weekly", Fraction: 0.09, Color: api.ColorGreen},
		}}},
		{ID: "chart", Accent: api.ColorRed, Actions: []api.Action{plain}, Trend: &api.TrendCard{Label: "S&P 500", Value: "7,046.57",
			Change: "−2.91%", Points: []float64{7258, 7241, 7266, 7230, 7202, 7188, 7150, 7171, 7120, 7098, 7046.57}}},
		{ID: "agenda", Actions: []api.Action{plain}, List: &api.ListCard{Header: "This week", Count: len(agenda), Items: agenda}},
	}
}

// longWidgets are cards with every short slot at its limit and long text beside it: the pull request list the live
// widget squeezed, a stat and a single gauge ring.
func longWidgets() []api.Widget {
	plain := api.Run("plain", "Show Plain Cards", nil)
	review := api.Run("bump", "Open the pull request", nil)
	fail, fix, refuse := api.Run("break", "Fail Renders", nil), api.Run("fix", "Fix Renders", nil), api.Run("refuse", "Refuse Renders", nil)
	return []api.Widget{
		{ID: "long-stat", Accent: api.ColorBlue, Actions: []api.Action{plain, fail, fix, refuse}, Stat: &api.StatCard{Value: "1,234.5k",
			Label: "Unread messages across every inbox and folder", Detail: "+12,345 today", Icon: "mail"}},
		{ID: "long-list", Actions: []api.Action{plain}, List: &api.ListCard{Header: "Pull requests to review", Count: 12, Items: []api.ListItem{
			{Title: "Make the extension builder render every widget it writes and report what was cut", Badge: "PR 45210", Color: api.ColorGreen, Action: &review},
			{Title: "Hyprland: new window rules for floating dialogs", Badge: "#375", Color: api.ColorGreen, Action: &review},
			{Title: "Bump MyGo", Badge: "#368", Color: api.ColorYellow},
			{Title: "Second page", Badge: "#1"},
		}}},
		{ID: "long-gauge", Accent: api.ColorOrange, Actions: []api.Action{plain}, Gauge: &api.GaugeCard{Rings: []api.GaugeRing{
			{Value: "16,000", Label: "Credits used of the monthly allowance", Fraction: 1},
		}}},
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
	case "refuse":
		state.Refused = true
	case "fix":
		state.Broken, state.Refused = false, false
	case "rich":
		state.Rich, state.Long = true, false
	case "long":
		state.Rich, state.Long = false, true
	case "plain":
		state.Rich, state.Long = false, false
	default:
		return api.Result{}, fmt.Errorf("unknown action %q: %w", in.Ref.ID, api.ErrInvalidInput)
	}
	return api.Result{}, ctx.Storage().Set("state", state)
}
