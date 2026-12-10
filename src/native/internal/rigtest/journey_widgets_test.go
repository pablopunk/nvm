//go:build rig

package rigtest

import (
	"testing"
	"time"
)

// widgetWait covers the first render of an extension's widgets, which starts its child process.
const widgetWait = 20 * time.Second

// TestJourneyRootWidgetsShowRunAndHide checks the widget strip under the root search field: an enabled extension's
// cards show on summon, a click runs a card's action, which hides the palette as a row's run does, and the next summon
// shows the card rendered again, and Hide Widgets on the extension's
// row in Extensions takes the cards away.
func TestJourneyRootWidgetsShowRunAndHide(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) { rootWidgetsJourney(t, theme) })
	}
}

func rootWidgetsJourney(t *testing.T, theme string) {
	home := t.TempDir()
	seedExtensionFolder(t, home, "acme.widgets")
	app := Launch(t, Options{Home: home, Theme: theme})
	openExtensionsView(t, app)
	enableThroughReview(t, app, "widgets", "Widgets fixture")
	hidePalette(t, app)

	must(t, app.SummonPalette())
	must(t, app.WaitForTogether(widgetWait, "Fixture City", "Fixture Artist", "Design review"))
	shoot(t, app, "widgets-1-root")

	card, err := app.WaitFor("Fixture City", elementWait)
	must(t, err)
	must(t, app.ClickNode(card))
	_, err = app.WaitPalette(hideWait, "hidden", isHidden)
	must(t, err)
	must(t, app.SummonPalette())
	_, err = app.WaitFor("16°", widgetWait)
	must(t, err)
	shoot(t, app, "widgets-2-after-click")

	must(t, app.Type("cl"))
	waitSearchValue(t, app, "cl")
	shoot(t, app, "widgets-3-typing-hides-strip")
	hidePalette(t, app)

	openExtensionsView(t, app)
	chooseExtensionRow(t, app, "widgets", "Widgets fixture")
	must(t, app.Key("ctrl+k"))
	_, err = app.WaitFor("Search actions", elementWait)
	must(t, err)
	waitForRow(t, app, "Hide Widgets", elementWait)
	shoot(t, app, "widgets-4-row-actions")
	must(t, app.Type("hide widgets"))
	waitForRow(t, app, "Hide Widgets", elementWait)
	must(t, app.Key("Return"))
	hidePalette(t, app)

	must(t, app.SummonPalette())
	time.Sleep(2 * time.Second)
	assertNoRow(t, app, "Fixture City")
	shoot(t, app, "widgets-5-hidden")
}
