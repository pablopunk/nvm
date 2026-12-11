//go:build rig

package rigtest

import "testing"

// TestJourneyWidgetCardTypesAtTheirLimitsAndStale shows every widget card type in the real strip, then the cards at
// their limits: the pull request list keeps a readable title beside the widest badge and a header with its count and
// page. A failing render then keeps the long cards, marked stale, until a render succeeds again. Cards the host refuses
// show its card saying the widget needs updating, whose Tweak with AI opens the extension's chat with a drafted message.
func TestJourneyWidgetCardTypesAtTheirLimitsAndStale(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) { widgetCardTypesJourney(t, theme) })
	}
}

func widgetCardTypesJourney(t *testing.T, theme string) {
	home := t.TempDir()
	seedExtensionFolder(t, home, "acme.widgets")
	app := Launch(t, Options{Home: home, Theme: theme})
	openExtensionsView(t, app)
	enableThroughReview(t, app, "widgets", "Widgets fixture")
	hidePalette(t, app)

	must(t, app.SummonPalette())
	must(t, app.WaitForTogether(widgetWait, "15°", "Fixture City", "Fixture Artist", "Today 10 Dec", "16:30"))
	shoot(t, app, "widget-cards-1-stat-media-list")

	runFirstCardAction(t, app, "Show Rich Cards")
	must(t, app.WaitForTogether(widgetWait, "9,982", "S&P 500", "−2.91%", "This week", "1/2"))
	shoot(t, app, "widget-cards-2-gauge-trend-list")

	runFirstCardAction(t, app, "Show Plain Cards")
	must(t, app.WaitForTogether(widgetWait, "Fixture City"))
	runFirstCardAction(t, app, "Show Long Cards")
	must(t, app.WaitForTogether(widgetWait, "1,234.5k", "Pull requests to review", "PR 45210", "12", "1/2", "16,000"))
	shoot(t, app, "widget-cards-3-at-their-limits")

	runFirstCardAction(t, app, "Fail Renders")
	_, err := app.WaitFor("Stale", widgetWait)
	must(t, err)
	must(t, app.WaitForTogether(elementWait, "1,234.5k", "Pull requests to review"))
	shoot(t, app, "widget-cards-4-stale")

	runFirstCardAction(t, app, "Fix Renders")
	must(t, app.WaitForTogether(widgetWait, "1,234.5k"))
	waitForRowGone(t, app, "Stale", widgetWait)

	runFirstCardAction(t, app, "Refuse Renders")
	must(t, app.WaitForTogether(widgetWait, "Widgets fixture", "This widget needs updating"))
	shoot(t, app, "widget-cards-5-needs-update")
	must(t, app.Key("Down"))
	must(t, app.Key("Return"))
	_, err = app.WaitFor("The strip refused this extension's widgets", elementWait)
	must(t, err)
	shoot(t, app, "widget-cards-6-tweak-with-ai")
}

// runFirstCardAction runs the action titled title from the first card's action menu, reached with the keyboard, and
// summons the palette again so the strip renders the cards the action changed. The rig now and then loses the ⌃K
// press while the strip redraws for a picture that just loaded, leaving the card focused with no menu, so a menu that
// does not open is reached again from a fresh summon, up to three times.
func runFirstCardAction(t *testing.T, app *App, title string) {
	t.Helper()
	for attempt := 1; ; attempt++ {
		must(t, app.Key("Down"))
		must(t, app.Key("ctrl+k"))
		if attempt == 3 {
			waitForRow(t, app, title, elementWait)
			break
		}
		if _, err := app.WaitFor(title, elementWait); err == nil {
			break
		}
		hidePalette(t, app)
		must(t, app.SummonPalette())
	}
	must(t, app.Type(title))
	must(t, app.Key("Return"))
	hidePalette(t, app)
	must(t, app.SummonPalette())
}
