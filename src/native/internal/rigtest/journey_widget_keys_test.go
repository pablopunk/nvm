//go:build rig

package rigtest

import "testing"

// TestJourneyWidgetStripKeyboard drives the root's widget strip with the keyboard alone: ArrowDown from the empty field
// rings the first card, the arrows move along the strip, Command-K lists the focused card's actions with the host's
// own, a card action swaps in the gauge, trend and paged list cards, and Command-Shift-Down flips the list's page of
// three items.
func TestJourneyWidgetStripKeyboard(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) { widgetStripKeyboardJourney(t, theme) })
	}
}

func widgetStripKeyboardJourney(t *testing.T, theme string) {
	home := t.TempDir()
	seedExtensionFolder(t, home, "acme.widgets")
	app := Launch(t, Options{Home: home, Theme: theme})
	openExtensionsView(t, app)
	enableThroughReview(t, app, "widgets", "Widgets fixture")
	hidePalette(t, app)

	must(t, app.SummonPalette())
	must(t, app.WaitForTogether(widgetWait, "Fixture City", "Fixture Artist", "Design review"))
	must(t, app.Key("ctrl+Down"))
	shoot(t, app, "widget-keys-1-first-card")

	must(t, app.Key("Right"))
	must(t, app.Key("Right"))
	shoot(t, app, "widget-keys-2-list-card")
	must(t, app.Key("ctrl+k"))
	waitForRow(t, app, "Open documentation", elementWait)
	waitForRow(t, app, "Hide Widgets", elementWait)
	shoot(t, app, "widget-keys-3-card-actions")
	must(t, app.Key("Escape"))

	must(t, app.Key("Left"))
	must(t, app.Key("Left"))
	must(t, app.Key("ctrl+k"))
	waitForRow(t, app, "Show Rich Cards", elementWait)
	must(t, app.Type("rich"))
	must(t, app.Key("Return"))
	hidePalette(t, app)

	must(t, app.SummonPalette())
	must(t, app.WaitForTogether(widgetWait, "9,982", "S&P 500", "This week"))
	must(t, app.Key("ctrl+Down"))
	shoot(t, app, "widget-keys-4-ring-card")
	must(t, app.Key("Right"))
	must(t, app.Key("Right"))
	must(t, app.Key("ctrl+shift+Down"))
	must(t, app.WaitForTogether(elementWait, "Planning", "Retro"))
	shoot(t, app, "widget-keys-5-list-page-2")

	must(t, app.Key("Up"))
	must(t, app.Type("cl"))
	waitSearchValue(t, app, "cl")
	shoot(t, app, "widget-keys-6-typing-returns-to-field")
}
