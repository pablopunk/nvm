//go:build rig

package rigtest

import "testing"

// A choice setting opens its choices as a list: the stored one is chosen and marked Current, Down moves to the next,
// and Enter saves it and returns to Settings, whose row then shows the new value.
func TestJourneySettingChoiceOpensAListToPickFrom(t *testing.T) {
	app := Launch(t, Options{Theme: "dark"})
	openRootCommand(t, app, "Settings", "Search Settings")
	must(t, app.Type("Menu Bar Icon"))
	waitForRow(t, app, "Menu Bar Icon Style", elementWait)
	capturePaletteStep(t, app, "choice-1-settings")
	must(t, app.Key("Return"))
	_, err := app.WaitFor("Search Menu Bar Icon Style", elementWait)
	must(t, err)
	waitForRow(t, app, "Filled Bolt", elementWait)
	_, err = app.WaitFor("Current", elementWait)
	must(t, err)
	capturePaletteStep(t, app, "choice-2-list")
	must(t, app.Key("Down"))
	must(t, app.Key("Return"))
	_, err = app.WaitFor("Search Settings", elementWait)
	must(t, err)
	must(t, app.Type("Menu Bar Icon"))
	waitForRow(t, app, "Menu Bar Icon Style", elementWait)
	_, err = app.WaitFor("Filled Bolt", elementWait)
	must(t, err)
	capturePaletteStep(t, app, "choice-3-saved")
}

func capturePaletteStep(t *testing.T, app *App, name string) {
	t.Helper()
	if _, err := app.CapturePalette(name); err != nil {
		t.Logf("capture %s: %v", name, err)
	}
}
